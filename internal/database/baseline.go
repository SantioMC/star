package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/tubblelive/star/internal/tampering"
	"github.com/vinovest/sqlx"
	"golang.org/x/sync/errgroup"
)

// this is pretty garbage and honestly likely needs a cleanup, but it is pretty important and it does work

var ErrUnknownTable = errors.New("table is not protected by integrity checks")

type TamperedRecords map[string]map[string]bool

type IntegrityPreflight struct {
	tampered TamperedRecords
	since    *uint32
}

type tablePlan struct {
	resignAll  bool
	oldColumns []string
	tampered   map[string]bool
	since      *uint32
}

type sealedTable struct {
	name     string
	columns  []string
	baseline func(ctx context.Context, db *Database, plan tablePlan) (int, error)
	sweep    func(ctx context.Context, db *Database, periodic bool, since *uint32, tampered map[string]bool) error
	trust    func(ctx context.Context, db *Database, key string) error
	discard  func(ctx context.Context, db *Database, key string) error
}

type integrityState struct {
	Name      string    `db:"name"`
	Value     string    `db:"value"`
	UpdatedAt time.Time `db:"updated_at"`
	MAC       string    `db:"mac"`
}

func (s *integrityState) canonical() []byte {
	return []byte("integrity_state:" + s.Name + ":" + s.Value)
}

// some garbage but it works
func tableOf[E any, T sealable[E]]() sealedTable {
	return sealedTable{
		name:    T(new(E)).SealTable(),
		columns: tampering.Columns(T(new(E))),
		baseline: func(ctx context.Context, db *Database, plan tablePlan) (int, error) {
			return baselineTable[E, T](ctx, db, plan)
		},
		sweep: func(ctx context.Context, db *Database, periodic bool, since *uint32, tampered map[string]bool) error {
			return eachBatch[E, T](ctx, db, since, func(rows []E) error {
				for idx := range rows {
					row := T(&rows[idx])
					if !tampering.Verify(db.config.Keys, row) {
						tampered[row.SealID()] = true
						db.reportTampered(ctx, row, periodic)
					}
				}

				if periodic {
					time.Sleep(100 * time.Millisecond)
				}

				return nil
			})
		},
		trust: func(ctx context.Context, db *Database, key string) error {
			return db.transaction(ctx, db.DB(), func(tx sqlx.ExtContext) error {
				if err := requireTampered[E, T](ctx, db, tx, key); err != nil {
					return err
				}

				return reseal[E, T](ctx, db, tx, []string{key}, nil)
			})
		},
		discard: func(ctx context.Context, db *Database, key string) error {
			return db.transaction(ctx, db.DB(), func(tx sqlx.ExtContext) error {
				if err := requireTampered[E, T](ctx, db, tx, key); err != nil {
					return err
				}

				table := T(new(E)).SealTable()
				_, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+keyColumn[E, T]()+`::text = $1`, key)

				return err
			})
		},
	}
}

var sealedTables = []sealedTable{
	tableOf[Settings](),
	tableOf[BackupSettings](),
	tableOf[Permission](),
	tableOf[Role](),
	tableOf[PermissionBinding](),
	tableOf[Provider](),
	tableOf[Application](),
	tableOf[ApplicationRoleBinding](),
	tableOf[ApplicationScope](),
	tableOf[Shortcut](),
	tableOf[ShortcutRoleBinding](),
	tableOf[SigningKey](),
	tableOf[Totp](),
	tableOf[Passkey](),
	tableOf[UserSuspension](),
	tableOf[UserDeletion](),
	tableOf[User](),
	tableOf[UserEmail](),
	tableOf[Account](),
	tableOf[RoleBinding](),
	tableOf[BackupCode](),
	tableOf[Impersonation](),
	tableOf[ApplicationGrant](),
	tableOf[LoginAttempts](),
	tableOf[TokenRevocation](),
	tableOf[SecurityAlert](),
	tableOf[Session](),
	tableOf[AuthorizationCode](),
	tableOf[DeviceAuthorization](),
	tableOf[PasswordReset](),
	tableOf[DeletionRequest](),
	tableOf[UserInvite](),
	tableOf[LoginFlow](),
	tableOf[PasskeyChallenge](),
}

func sealedTableNames() []string {
	names := make([]string, len(sealedTables))
	for idx, table := range sealedTables {
		names[idx] = table.name
	}

	return names
}

func findSealedTable(name string) (sealedTable, error) {
	for _, table := range sealedTables {
		if table.name == name {
			return table, nil
		}
	}

	return sealedTable{}, ErrUnknownTable
}

func requireTampered[E any, T sealable[E]](ctx context.Context, db *Database, tx sqlx.QueryerContext, key string) error {
	rows, err := selectByKeys[E, T](ctx, tx, []string{key}, ` FOR UPDATE`)
	if err != nil {
		return err
	} else if len(rows) == 0 {
		return ErrRecordMissing
	} else if tampering.Verify(db.config.Keys, T(&rows[0])) {
		return ErrRecordIntact
	}

	return nil
}

func (db *Database) TrustRecord(ctx context.Context, table string, key string) error {
	sealed, err := findSealedTable(table)
	if err != nil {
		return err
	}

	return sealed.trust(ctx, db, key)
}

func (db *Database) DiscardRecord(ctx context.Context, table string, key string) error {
	sealed, err := findSealedTable(table)
	if err != nil {
		return err
	}

	return sealed.discard(ctx, db, key)
}

func eachBatch[E any, T sealable[E]](ctx context.Context, db *Database, since *uint32, fn func(rows []E) error) error {
	table := T(new(E)).SealTable()
	key := keyColumn[E, T]()
	query := `SELECT * FROM ` + table + ` WHERE ` + key + `::text > $1`
	args := []any{""}

	if since != nil {
		query += ` AND age(xmin) <= age($2::text::xid)`
		args = append(args, strconv.FormatUint(uint64(*since), 10))
	}

	query += ` ORDER BY ` + key + `::text LIMIT 5000`

	for {
		rows, err := sqlx.ListContext[E](ctx, db.DB(), query, args...)
		if err != nil || len(rows) == 0 {
			return err
		}

		args[0] = T(&rows[len(rows)-1]).SealID()
		if err := fn(rows); err != nil {
			return err
		}
	}
}

func baselineTable[E any, T sealable[E]](ctx context.Context, db *Database, plan tablePlan) (int, error) {
	keys := db.config.Keys
	resealed := 0

	err := eachBatch[E, T](ctx, db, plan.since, func(rows []E) error {
		stale := []E{}

		for idx := range rows {
			row := T(&rows[idx])

			switch {
			case tampering.Verify(keys, row):
				if !tampering.IsCurrent(keys, row) {
					stale = append(stale, rows[idx])
				}
			case plan.resignAll:
				stale = append(stale, rows[idx])
				resealed++
			case plan.oldColumns != nil && tampering.VerifyColumns(keys, row, plan.oldColumns):
				stale = append(stale, rows[idx])
			case plan.tampered != nil && !plan.tampered[row.SealID()]:
				stale = append(stale, rows[idx])
				resealed++
			default:
				db.reportTampered(ctx, row, false)
			}
		}

		if len(stale) == 0 {
			return nil
		}

		return db.transaction(ctx, db.DB(), func(tx sqlx.ExtContext) error {
			return reseal[E, T](ctx, db, tx, idsOf[E, T](stale), stale)
		})
	})

	return resealed, err
}

func (db *Database) state(ctx context.Context, name string) (*integrityState, bool, error) {
	state, err := sqlx.OneContext[integrityState](ctx, db.DB(), `SELECT * FROM integrity_state WHERE name = $1`, name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}

	return &state, db.config.Keys.VerifyMAC(state.canonical(), state.MAC), nil
}

func (db *Database) saveState(ctx context.Context, name string, value string) error {
	state := integrityState{Name: name, Value: value, UpdatedAt: time.Now()}
	state.MAC = db.config.Keys.MAC(state.canonical())

	_, err := db.DB().ExecContext(
		ctx,
		`
		INSERT INTO integrity_state (name, value, updated_at, mac) VALUES ($1, $2, $3, $4)
		ON CONFLICT (name) DO UPDATE SET value = $2, updated_at = $3, mac = $4
		`,
		state.Name,
		state.Value,
		state.UpdatedAt,
		state.MAC,
	)

	return err
}

func (db *Database) saveJSONState(ctx context.Context, name string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return db.saveState(ctx, name, string(encoded))
}

func (db *Database) manifest(ctx context.Context) (map[string][]string, bool, bool, error) {
	state, valid, err := db.state(ctx, "@manifest")
	if err != nil || state == nil || !valid {
		return nil, state != nil, false, err
	}

	manifest := map[string][]string{}
	if err := json.Unmarshal([]byte(state.Value), &manifest); err != nil {
		return nil, true, false, nil
	}

	return manifest, true, true, nil
}

func (db *Database) saveManifest(ctx context.Context) error {
	manifest := map[string][]string{}
	for _, table := range sealedTables {
		manifest[table.name] = table.columns
	}

	return db.saveJSONState(ctx, "@manifest", manifest)
}

// uhhh, yeah. this catalogs the current layout of the sealed tables
func (db *Database) schemaEntries(ctx context.Context, tables []string) ([]string, error) {
	return sqlx.ListContext[string](
		ctx,
		db.DB(),
		`
		SELECT entry FROM (
			SELECT 'default ' || class.relname || '.' || attribute.attname || ' = ' || pg_get_expr(defaults.adbin, defaults.adrelid) AS entry
			FROM pg_attrdef defaults
			JOIN pg_class class ON class.oid = defaults.adrelid
			JOIN pg_attribute attribute ON attribute.attrelid = defaults.adrelid AND attribute.attnum = defaults.adnum
			WHERE class.relnamespace = 'public'::regnamespace AND class.relname = ANY($1)
			UNION ALL
			SELECT 'trigger ' || class.relname || '.' || trigger.tgname
			FROM pg_trigger trigger
			JOIN pg_class class ON class.oid = trigger.tgrelid
			WHERE NOT trigger.tgisinternal AND class.relnamespace = 'public'::regnamespace AND class.relname = ANY($1)
			UNION ALL
			SELECT 'rule ' || tablename || '.' || rulename FROM pg_rules WHERE schemaname = 'public' AND tablename = ANY($1)
			UNION ALL
			SELECT 'policy ' || tablename || '.' || policyname FROM pg_policies WHERE schemaname = 'public' AND tablename = ANY($1)
		) entries
		ORDER BY entry
		`,
		pq.StringArray(tables),
	)
}

func (db *Database) schemaChanges(ctx context.Context, manifest map[string][]string) ([]string, error) {
	tables := []string{}
	for _, name := range sealedTableNames() {
		if _, known := manifest[name]; known {
			tables = append(tables, name)
		}
	}

	current, err := db.schemaEntries(ctx, tables)
	if err != nil {
		return nil, err
	}

	state, valid, err := db.state(ctx, "@schema")
	if err != nil {
		return nil, err
	} else if state == nil || !valid {
		return []string{"the recorded schema of protected tables is missing or was modified"}, nil
	}

	stored := []string{}
	if err := json.Unmarshal([]byte(state.Value), &stored); err != nil {
		return []string{"the recorded schema of protected tables is unreadable"}, nil
	}

	changes := []string{}
	for _, entry := range current {
		table, _, _ := strings.Cut(strings.SplitN(entry, " ", 2)[1], ".")
		if !slices.Contains(stored, entry) && slices.Contains(tables, table) {
			changes = append(changes, "added "+entry)
		}
	}

	for _, entry := range stored {
		if !slices.Contains(current, entry) {
			changes = append(changes, "removed "+entry)
		}
	}

	return changes, nil
}

func (db *Database) saveSchema(ctx context.Context) error {
	entries, err := db.schemaEntries(ctx, sealedTableNames())
	if err != nil {
		return err
	}

	return db.saveJSONState(ctx, "@schema", entries)
}

func (db *Database) integrityReady(ctx context.Context) bool {
	exists, err := sqlx.OneContext[bool](ctx, db.DB(), `SELECT to_regclass('integrity_state') IS NOT NULL`)
	return err == nil && exists
}

func (db *Database) hasSealedRows(ctx context.Context) (bool, error) {
	for _, table := range sealedTables {
		sealed, err := sqlx.OneContext[bool](ctx, db.DB(), `SELECT EXISTS (SELECT 1 FROM `+table.name+` WHERE mac IS NOT NULL)`)
		if err != nil || sealed {
			return sealed, err
		}
	}

	return false, nil
}

func (db *Database) PrepareIntegrity(ctx context.Context) (*IntegrityPreflight, error) {
	preflight := &IntegrityPreflight{tampered: TamperedRecords{}}
	keys := db.config.Keys

	if keys.Compromised && !db.config.AllowResigning {
		return nil, errors.New("APP_TOKEN_COMPROMISED requires ALLOW_RESIGNING=true to be set, do so if the current database values look good")
	}

	if !db.integrityReady(ctx) || keys.Compromised {
		return preflight, nil
	}

	manifest, _, valid, err := db.manifest(ctx)
	if err != nil || !valid {
		return preflight, err
	}

	if !db.config.AllowResigning {
		changes, err := db.schemaChanges(ctx, manifest)
		if err != nil {
			return nil, err
		}

		if len(changes) > 0 {
			return nil, fmt.Errorf("protected tables were changed outside of Star (%s), undo the changes or set ALLOW_RESIGNING=true to accept them", strings.Join(changes, "; "))
		}
	}

	pending, err := db.hasPendingMigrations()
	if err != nil || !pending {
		return preflight, err
	}

	for _, table := range sealedTables {
		if slices.Equal(manifest[table.name], table.columns) {
			preflight.tampered[table.name] = map[string]bool{}
		}
	}

	err = eachTable(func(table sealedTable) error {
		tampered, ok := preflight.tampered[table.name]
		if !ok {
			return nil
		}

		return table.sweep(ctx, db, false, nil, tampered)
	})

	if err != nil {
		return nil, err
	}

	watermark, err := db.currentWatermark(ctx)
	if err != nil {
		return nil, err
	}

	preflight.since = &watermark
	return preflight, nil
}

func eachTable(fn func(table sealedTable) error) error {
	var group errgroup.Group
	group.SetLimit(4)

	for _, table := range sealedTables {
		group.Go(func() error {
			return fn(table)
		})
	}

	return group.Wait()
}

func (db *Database) sweepWatermark(ctx context.Context) (*uint32, error) {
	state, valid, err := db.state(ctx, "@sweep")
	if err != nil || state == nil || !valid {
		return nil, err
	}

	parsed, err := strconv.ParseUint(state.Value, 10, 32)
	if err != nil {
		return nil, nil
	}

	age, err := sqlx.OneContext[int64](ctx, db.DB(), `SELECT age($1::text::xid)`, state.Value)
	if err != nil || age < 0 {
		return nil, err
	}

	watermark := uint32(parsed)
	return &watermark, nil
}

func (db *Database) currentWatermark(ctx context.Context) (uint32, error) {
	snapshot, err := sqlx.OneContext[uint64](ctx, db.DB(), `SELECT pg_snapshot_xmin(pg_current_snapshot())::text::bigint`)
	if err != nil {
		return 0, err
	}

	return uint32(snapshot), nil
}

func (db *Database) SweepIntegrity(ctx context.Context) {
	manifest, _, valid, err := db.manifest(ctx)
	if err != nil {
		slog.Warn("failed to load the integrity manifest", "err", err)
		return
	}

	if !valid {
		db.raiseAlert(ctx, &SecurityAlert{
			Kind:     SecurityAlertMarkerTampered,
			Severity: SecurityAlertSeverityHigh,
			Message:  "The integrity manifest is missing or invalid, it may have been modified outside of Star",
			Data:     map[string]any{"table": "integrity_state"},
		})
	} else if changes, err := db.schemaChanges(ctx, manifest); err == nil && len(changes) > 0 {
		db.raiseAlert(ctx, &SecurityAlert{
			Kind:     SecurityAlertSchemaChanged,
			Severity: SecurityAlertSeverityHigh,
			Message:  "Protected tables were changed outside of Star: " + strings.Join(changes, "; "),
			Data:     map[string]any{"table": "integrity_state", "changes": changes},
		})
	}

	since, err := db.sweepWatermark(ctx)
	if err != nil {
		slog.Warn("failed to load the integrity sweep watermark", "err", err)
		return
	}

	watermark, err := db.currentWatermark(ctx)
	if err != nil {
		slog.Warn("failed to read the current transaction watermark", "err", err)
		return
	}

	started := time.Now()
	err = eachTable(func(table sealedTable) error {
		err := table.sweep(ctx, db, true, since, map[string]bool{})
		if err != nil {
			slog.Warn("failed to sweep table for tampering", "table", table.name, "err", err)
		}

		return err
	})

	if err != nil {
		return
	}

	if err := db.saveState(ctx, "@sweep", strconv.FormatUint(uint64(watermark), 10)); err != nil {
		slog.Warn("failed to save the integrity sweep watermark", "err", err)
	}

	slog.Info("finished the integrity sweep", "elapsed", time.Since(started), "full", since == nil)
}

func (db *Database) EnsureIntegrity(ctx context.Context, migrated bool, preflight *IntegrityPreflight) error {
	allow := db.config.AllowResigning
	if allow {
		slog.Warn("ALLOW_RESIGNING is set, every protected record is signed as it is now, remove it once Star has started")
	}

	if err := db.purgeCompromisedCredentials(ctx); err != nil {
		return err
	}

	manifest, exists, valid, err := db.manifest(ctx)
	if err != nil {
		return err
	}

	sealed, err := db.hasSealedRows(ctx)
	if err != nil {
		return err
	}

	sealing, sealingValid, err := db.state(ctx, "@sealing")
	if err != nil {
		return err
	}

	first := (!exists && !sealed) || (sealing != nil && sealingValid)
	if first {
		if err := db.saveState(ctx, "@sealing", time.Now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}

	if !first && !valid && !allow {
		db.raiseAlert(ctx, &SecurityAlert{
			Kind:     SecurityAlertMarkerTampered,
			Severity: SecurityAlertSeverityHigh,
			Message:  "The integrity manifest is missing or invalid, nothing was signed again and unsigned records stay ignored",
			Data:     map[string]any{"table": "integrity_state"},
		})
	}

	resignAll := first || allow
	for _, table := range sealedTables {
		plan := tablePlan{resignAll: resignAll}
		previous, known := manifest[table.name]

		switch {
		case resignAll:
		case valid && !known:
			plan.resignAll = true
		case valid && !slices.Equal(previous, table.columns):
			if isSubset(previous, table.columns) {
				plan.oldColumns = previous
			} else {
				plan.resignAll = true
			}
		case valid && migrated:
			plan.tampered = preflight.tampered[table.name]

			if len(db.config.Keys.Previous) == 0 {
				plan.since = preflight.since
			}
		}

		idle := !plan.resignAll && plan.oldColumns == nil && plan.tampered == nil
		if idle && len(db.config.Keys.Previous) == 0 {
			continue
		}

		resealed, err := table.baseline(ctx, db, plan)
		if err != nil {
			return fmt.Errorf("failed to seal %s: %w", table.name, err)
		}

		db.reportResealed(ctx, table.name, resealed, first)

		if plan.resignAll && table.name == "users" {
			if err := db.trustAllUserStates(ctx); err != nil {
				return fmt.Errorf("failed to record user security state: %w", err)
			}
		}
	}

	if err := db.saveManifest(ctx); err != nil {
		return err
	}

	if err := db.saveSchema(ctx); err != nil {
		return err
	}

	_, err = db.DB().ExecContext(ctx, `DELETE FROM integrity_state WHERE name = '@sealing'`)
	return err
}

func isSubset(subset []string, set []string) bool {
	for _, item := range subset {
		if !slices.Contains(set, item) {
			return false
		}
	}

	return true
}

func (db *Database) reportResealed(ctx context.Context, table string, resealed int, first bool) {
	if resealed == 0 {
		return
	}

	if first {
		slog.Info("sealed existing records", "table", table, "records", resealed)
		return
	}

	slog.Warn("signed records again", "table", table, "records", resealed)
	db.raiseAlert(ctx, &SecurityAlert{
		Kind:     SecurityAlertTableResealed,
		Severity: SecurityAlertSeverityMedium,
		Message:  fmt.Sprintf("%d %s records were signed again during startup, after an upgrade or because ALLOW_RESIGNING was set", resealed, table),
		Data:     map[string]any{"table": table, "records": resealed, "at": time.Now()},
	})
}

func (db *Database) trustAllUserStates(ctx context.Context) error {
	userIDs, err := sqlx.ListContext[string](
		ctx,
		db.DB(),
		`
		SELECT user_id FROM totp
		UNION SELECT user_id FROM passkeys
		UNION SELECT user_id FROM user_suspensions
		UNION SELECT id FROM users WHERE security_digest IS NOT NULL
		`,
	)

	if err != nil {
		return err
	}

	for _, userID := range userIDs {
		err := db.TrustUserSecurityState(ctx, userID)
		if err != nil && !errors.Is(err, ErrRecordIntact) && !errors.Is(err, ErrRecordMissing) {
			return err
		}
	}

	return nil
}

func (db *Database) purgeCompromisedCredentials(ctx context.Context) error {
	keys := db.config.Keys
	if !keys.Compromised {
		return nil
	}

	state, valid, err := db.state(ctx, "@keyring")
	if err != nil || (state != nil && valid && state.Value == keys.Current.ID) {
		return err
	}

	tables := []string{"sessions", "authorization_codes", "device_authorizations", "password_resets", "deletion_requests", "login_flows", "passkey_challenges"}
	for _, table := range tables {
		if _, err := db.DB().ExecContext(ctx, `DELETE FROM `+table); err != nil {
			return err
		}
	}

	db.raiseAlert(ctx, &SecurityAlert{
		Kind:     SecurityAlertKeyCompromised,
		Severity: SecurityAlertSeverityHigh,
		Message:  "APP_TOKEN was marked as compromised, all sessions, authentication factors, passkeys, and ephemeral data was revoked. Please rotate signing keys as previous tokens are still in-use, and rotate any saved tokens inside of Star as extra precaution.",
		Data:     map[string]any{"table": "integrity_state", "record": keys.Current.ID},
	})

	return db.saveState(ctx, "@keyring", keys.Current.ID)
}

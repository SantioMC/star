package database

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/vinovest/sqlx"
)

type ImportConflict string

const (
	ImportConflictID       ImportConflict = "id"
	ImportConflictUsername ImportConflict = "username"
	ImportConflictEmail    ImportConflict = "email"
)

type ImportedIdentity struct {
	User    *User
	Emails  []UserEmail
	Account *Account
}

type ImportCheckpoint func(conflicts map[string]ImportConflict) (string, *ImportProgress)

type existingUser struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

func (db *Database) ImportIdentities(ctx context.Context, identities []ImportedIdentity, checkpoint ImportCheckpoint) error {
	conflicts := map[string]ImportConflict{}

	return db.transaction(ctx, db.DB(), func(tx sqlx.ExtContext) error {
		if err := findImportConflicts(ctx, tx, identities, conflicts); err != nil {
			return err
		}

		pending := slices.DeleteFunc(slices.Clone(identities), func(identity ImportedIdentity) bool {
			_, conflicted := conflicts[identity.User.ID]
			return conflicted
		})

		users, err := insertImportedUsers(ctx, tx, pending)
		if err != nil {
			return err
		}

		pending, _ = rejectImported(pending, conflicts, ImportConflictUsername, func(identity ImportedIdentity) bool {
			return !users[identity.User.ID]
		})

		emails, err := db.insertImportedEmails(ctx, tx, pending)
		if err != nil {
			return err
		}

		pending, rejected := rejectImported(pending, conflicts, ImportConflictEmail, func(identity ImportedIdentity) bool {
			return slices.ContainsFunc(identity.Emails, func(email UserEmail) bool {
				return !emails[email.ID]
			})
		})

		if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ANY($1)`, pq.StringArray(rejected)); err != nil {
			return err
		}

		if err := insertImportedAccounts(ctx, tx, pending); err != nil {
			return err
		}

		if err := deleteImportedPendingEmails(ctx, tx, pending); err != nil {
			return err
		}

		if err := db.sealImported(ctx, tx, pending); err != nil {
			return err
		}

		id, progress := checkpoint(conflicts)
		return recordImportProgress(ctx, tx, id, progress)
	})
}

func findImportConflicts(ctx context.Context, tx sqlx.ExtContext, identities []ImportedIdentity, conflicts map[string]ImportConflict) error {
	ids := make([]string, len(identities))
	names := make([]string, len(identities))
	addresses := []string{}

	for idx, identity := range identities {
		ids[idx] = identity.User.ID
		names[idx] = strings.ToLower(identity.User.Name)
		addresses = append(addresses, identity.VerifiedAddresses()...)
	}

	users, err := sqlx.ListContext[existingUser](
		ctx,
		tx,
		`SELECT id, LOWER(name) AS name FROM users WHERE id = ANY($1) OR LOWER(name) = ANY($2)`,
		pq.StringArray(ids),
		pq.StringArray(names),
	)

	if err != nil {
		return err
	}

	taken, err := sqlx.ListContext[string](
		ctx,
		tx,
		`SELECT LOWER(email) FROM user_emails WHERE verified = TRUE AND LOWER(email) = ANY($1)`,
		pq.StringArray(addresses),
	)

	if err != nil {
		return err
	}

	existingIDs := map[string]bool{}
	existingNames := map[string]bool{}

	for _, user := range users {
		existingIDs[user.ID] = true
		existingNames[user.Name] = true
	}

	takenAddresses := setOf(taken)
	for _, identity := range identities {
		if existingIDs[identity.User.ID] {
			conflicts[identity.User.ID] = ImportConflictID
		} else if existingNames[strings.ToLower(identity.User.Name)] {
			conflicts[identity.User.ID] = ImportConflictUsername
		} else if slices.ContainsFunc(identity.VerifiedAddresses(), func(address string) bool { return takenAddresses[address] }) {
			conflicts[identity.User.ID] = ImportConflictEmail
		}
	}

	return nil
}

func (identity ImportedIdentity) VerifiedAddresses() []string {
	addresses := []string{}
	for _, email := range identity.Emails {
		if email.Verified {
			addresses = append(addresses, strings.ToLower(email.Email))
		}
	}

	return addresses
}

func setOf(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}

	return set
}

func rejectImported(
	identities []ImportedIdentity,
	conflicts map[string]ImportConflict,
	reason ImportConflict,
	rejected func(ImportedIdentity) bool,
) ([]ImportedIdentity, []string) {
	removed := []string{}

	kept := slices.DeleteFunc(identities, func(identity ImportedIdentity) bool {
		if !rejected(identity) {
			return false
		}

		conflicts[identity.User.ID] = reason
		removed = append(removed, identity.User.ID)
		return true
	})

	return kept, removed
}

func insertImportedUsers(ctx context.Context, tx sqlx.ExtContext, identities []ImportedIdentity) (map[string]bool, error) {
	count := len(identities)
	ids := make([]string, count)
	names := make([]string, count)
	firstNames := make([]*string, count)
	lastNames := make([]*string, count)
	birthdays := make([]*string, count)
	created := make([]time.Time, count)

	for idx, identity := range identities {
		user := identity.User
		ids[idx] = user.ID
		names[idx] = user.Name
		firstNames[idx] = user.FirstName
		lastNames[idx] = user.LastName
		created[idx] = user.CreatedAt

		if user.Birthday != nil {
			birthdays[idx] = new(user.Birthday.String())
		}
	}

	inserted, err := sqlx.ListContext[string](
		ctx,
		tx,
		`
		INSERT INTO users (id, name, type, first_name, last_name, birthday, created_at)
		SELECT id, name, $7, first_name, last_name, birthday, created_at
		FROM unnest($1::TEXT[], $2::TEXT[], $3::TEXT[], $4::TEXT[], $5::DATE[], $6::TIMESTAMPTZ[])
			AS imported(id, name, first_name, last_name, birthday, created_at)
		ON CONFLICT DO NOTHING
		RETURNING id
		`,
		ids, names, firstNames, lastNames, birthdays, created, UserTypeRegular,
	)

	return setOf(inserted), err
}

func (db *Database) insertImportedEmails(ctx context.Context, tx sqlx.ExtContext, identities []ImportedIdentity) (map[string]bool, error) {
	ids := []string{}
	userIDs := []string{}
	addresses := []string{}
	codes := []string{}
	verified := []bool{}
	primary := []bool{}
	selfAsserted := []bool{}
	created := []time.Time{}

	for _, identity := range identities {
		for _, email := range identity.Emails {
			ids = append(ids, email.ID)
			userIDs = append(userIDs, email.UserID)
			addresses = append(addresses, email.Email)
			codes = append(codes, db.config.Keys.Hash(email.Code))
			verified = append(verified, email.Verified)
			primary = append(primary, email.Primary)
			selfAsserted = append(selfAsserted, email.SelfAsserted)
			created = append(created, email.CreatedAt)
		}
	}

	inserted, err := sqlx.ListContext[string](
		ctx,
		tx,
		`
		INSERT INTO user_emails (id, user_id, email, code, code_expires_at, verified, preferred, self_asserted, created_at)
		SELECT id, user_id, email, code, $9, verified, preferred, self_asserted, created_at
		FROM unnest($1::TEXT[], $2::TEXT[], $3::TEXT[], $4::TEXT[], $5::BOOLEAN[], $6::BOOLEAN[], $7::BOOLEAN[], $8::TIMESTAMPTZ[])
			AS imported(id, user_id, email, code, verified, preferred, self_asserted, created_at)
		ON CONFLICT DO NOTHING
		RETURNING id
		`,
		ids, userIDs, addresses, codes, verified, primary, selfAsserted, created, time.Now().Add(time.Minute*15),
	)

	return setOf(inserted), err
}

func insertImportedAccounts(ctx context.Context, tx sqlx.ExtContext, identities []ImportedIdentity) error {
	ids := []string{}
	userIDs := []string{}
	passwords := []*string{}
	algorithms := []string{}
	changeRequired := []bool{}
	names := []*string{}
	addresses := []*string{}
	created := []time.Time{}

	for _, identity := range identities {
		account := identity.Account
		if account == nil {
			continue
		}

		ids = append(ids, account.ID)
		userIDs = append(userIDs, account.UserID)
		passwords = append(passwords, account.Password)
		algorithms = append(algorithms, string(account.PasswordAlg))
		changeRequired = append(changeRequired, account.PasswordChangeRequired)
		names = append(names, account.Name)
		addresses = append(addresses, account.Email)
		created = append(created, account.CreatedAt)
	}

	_, err := tx.ExecContext(
		ctx,
		`
		INSERT INTO accounts (id, user_id, type, password, password_alg, password_change_required, account_name, account_email, created_at)
		SELECT id, user_id, 'internal', password, password_alg, password_change_required, account_name, account_email, created_at
		FROM unnest($1::TEXT[], $2::TEXT[], $3::TEXT[], $4::TEXT[], $5::BOOLEAN[], $6::TEXT[], $7::TEXT[], $8::TIMESTAMPTZ[])
			AS imported(id, user_id, password, password_alg, password_change_required, account_name, account_email, created_at)
		`,
		ids, userIDs, passwords, algorithms, changeRequired, names, addresses, created,
	)

	return err
}

func deleteImportedPendingEmails(ctx context.Context, tx sqlx.ExtContext, identities []ImportedIdentity) error {
	addresses := []string{}
	ids := []string{}

	for _, identity := range identities {
		addresses = append(addresses, identity.VerifiedAddresses()...)

		for _, email := range identity.Emails {
			ids = append(ids, email.ID)
		}
	}

	_, err := tx.ExecContext(
		ctx,
		`DELETE FROM user_emails WHERE LOWER(email) = ANY($1) AND verified = FALSE AND NOT (id = ANY($2))`,
		pq.StringArray(addresses),
		pq.StringArray(ids),
	)

	return err
}

func (db *Database) sealImported(ctx context.Context, tx sqlx.ExtContext, identities []ImportedIdentity) error {
	users := []string{}
	emails := []string{}
	accounts := []string{}

	for _, identity := range identities {
		users = append(users, identity.User.ID)

		for _, email := range identity.Emails {
			emails = append(emails, email.ID)
		}

		if identity.Account != nil {
			accounts = append(accounts, identity.Account.ID)
		}
	}

	if err := reseal[User](ctx, db, tx, users, nil); err != nil {
		return err
	}

	if err := reseal[UserEmail](ctx, db, tx, emails, nil); err != nil {
		return err
	}

	return reseal[Account](ctx, db, tx, accounts, nil)
}

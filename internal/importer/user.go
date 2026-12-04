package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/tubblelive/star/internal/birthday"
	"github.com/tubblelive/star/internal/cryptography"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/database/models"
	"github.com/tubblelive/star/internal/email"
	"github.com/tubblelive/star/internal/username"
)

type User struct {
	ID                     string     `json:"id" validate:"required,max=64"`
	Username               string     `json:"username" validate:"required"`
	FirstName              *string    `json:"first_name" validate:"omitempty,max=255"`
	LastName               *string    `json:"last_name" validate:"omitempty,max=255"`
	Birthday               *string    `json:"birthday" validate:"omitempty,max=10"`
	Emails                 []Email    `json:"emails" validate:"max=10,dive"`
	PasswordHash           *string    `json:"password_hash" validate:"omitempty,max=255"`
	PasswordChangeRequired bool       `json:"password_change_required"`
	CreatedAt              *time.Time `json:"created_at"`
}

type Email struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Verified bool   `json:"verified"`
	Primary  bool   `json:"primary"`
}

type batch struct {
	failures   []database.ImportFailure
	identities []database.ImportedIdentity
	lines      map[string]int64
}

var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:|@+-]*$`)
var validate = newValidator()

var conflictReasons = map[database.ImportConflict]string{
	database.ImportConflictID:       "a user with this id already exists",
	database.ImportConflictUsername: "username already taken",
	database.ImportConflictEmail:    "a verified email is already in use",
}

func newValidator() *validator.Validate {
	instance := validator.New(validator.WithRequiredStructEnabled())
	instance.RegisterTagNameFunc(func(field reflect.StructField) string {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		return name
	})

	return instance
}

func prepare(settings *database.Settings, rows []json.RawMessage, lines []int64) *batch {
	prepared := &batch{lines: map[string]int64{}}
	claimed := newClaims()

	for idx, raw := range rows {
		line := lines[idx]

		var row User
		if err := json.Unmarshal(raw, &row); err != nil {
			prepared.fail(line, row.ID, strings.TrimPrefix(err.Error(), "json: "))
			continue
		}

		identity, err := build(settings, &row)
		if err != nil {
			prepared.fail(line, row.ID, err.Error())
			continue
		}

		if err := claimed.claim(identity); err != nil {
			prepared.fail(line, row.ID, err.Error())
			continue
		}

		prepared.lines[row.ID] = line
		prepared.identities = append(prepared.identities, identity)
	}

	return prepared
}

func (b *batch) fail(line int64, id string, reason string) {
	b.failures = append(b.failures, database.ImportFailure{Line: line, UserID: id, Reason: reason})
}

func (b *batch) resolve(conflicts map[string]database.ImportConflict) (int64, []database.ImportFailure) {
	imported := int64(0)
	failures := slices.Clone(b.failures)

	for _, identity := range b.identities {
		conflict, conflicted := conflicts[identity.User.ID]
		if !conflicted {
			imported++
			continue
		}

		failures = append(failures, database.ImportFailure{
			Line:   b.lines[identity.User.ID],
			UserID: identity.User.ID,
			Reason: conflictReasons[conflict],
		})
	}

	return imported, failures
}

func build(settings *database.Settings, row *User) (database.ImportedIdentity, error) {
	var identity database.ImportedIdentity

	if err := validate.Struct(row); err != nil {
		return identity, describe(err)
	}

	if !validID.MatchString(row.ID) {
		return identity, errors.New("id must start with a letter or number and may only contain letters, numbers and . _ : | @ + -")
	} else if slices.Contains([]string{"me", "register", "login", "session", "password", "import"}, strings.ToLower(row.ID)) {
		return identity, errors.New("id is reserved")
	}

	name, err := username.ValidateUsername(row.Username, settings.GetUsernameSettings())
	if err != nil {
		return identity, err
	}

	created := time.Now()
	if row.CreatedAt != nil {
		created = *row.CreatedAt
	}

	if created.After(time.Now()) {
		return identity, errors.New("created_at must not be in the future")
	}

	declaredBirthday, err := parseBirthday(settings, row.Birthday)
	if err != nil {
		return identity, err
	}

	identity.User = &database.User{
		ID:        row.ID,
		Name:      name,
		Type:      database.UserTypeRegular,
		FirstName: optional(row.FirstName),
		LastName:  optional(row.LastName),
		Birthday:  declaredBirthday,
		CreatedAt: created,
	}

	if identity.Emails, err = buildEmails(settings, row, created); err != nil {
		return identity, err
	}

	identity.Account, err = buildAccount(row, &identity, created)
	return identity, err
}

func describe(err error) error {
	var invalid validator.ValidationErrors
	if !errors.As(err, &invalid) || len(invalid) == 0 {
		return err
	}

	field := invalid[0]
	namespace := strings.TrimPrefix(field.Namespace(), "User.")

	if field.Param() != "" {
		return fmt.Errorf("field '%s' must be %s=%s", namespace, field.Tag(), field.Param())
	}

	return fmt.Errorf("field '%s' must be %s", namespace, field.Tag())
}

func optional(value *string) *string {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}

func parseBirthday(settings *database.Settings, value *string) (*models.Date, error) {
	if !settings.TrackBirthdays {
		return nil, nil
	}

	declared, err := birthday.Parse(value)
	if err != nil || declared == nil {
		return nil, err
	}

	return declared, settings.GetAgePolicy().Check(declared)
}

func buildEmails(settings *database.Settings, row *User, created time.Time) ([]database.UserEmail, error) {
	primaries := 0
	addresses := map[string]bool{}
	emails := make([]database.UserEmail, len(row.Emails))

	for idx, imported := range row.Emails {
		address := strings.TrimSpace(imported.Email)
		normalized := strings.ToLower(address)

		if addresses[normalized] {
			return nil, fmt.Errorf("email %s is listed more than once", address)
		}

		if err := settings.GetEmailDomainPolicy().Check(address); err != nil {
			return nil, err
		}

		if imported.Primary {
			primaries++
		}

		addresses[normalized] = true
		emails[idx] = database.UserEmail{
			ID:           database.CreateID(database.EmailKey),
			UserID:       row.ID,
			Email:        address,
			Verified:     imported.Verified || !settings.EmailVerification,
			SelfAsserted: !imported.Verified && !settings.EmailVerification,
			Primary:      imported.Primary,
			Code:         email.CreateCode(settings.EmailCodeLength),
			CreatedAt:    created,
		}
	}

	if primaries > 1 {
		return nil, errors.New("only one email may be primary")
	}

	verified := slices.IndexFunc(emails, func(email database.UserEmail) bool {
		return email.Verified
	})

	primary := slices.IndexFunc(emails, func(email database.UserEmail) bool {
		return email.Primary
	})

	if primary >= 0 && verified >= 0 && !emails[primary].Verified {
		return nil, errors.New("the primary email must be verified when the user has a verified email")
	}

	if primary < 0 && len(emails) > 0 {
		emails[max(verified, 0)].Primary = true
	}

	return emails, nil
}

func buildAccount(row *User, identity *database.ImportedIdentity, created time.Time) (*database.Account, error) {
	hash := optional(row.PasswordHash)
	if hash == nil {
		return nil, nil
	}

	algorithm, err := cryptography.ValidateImportedHash(*hash)
	if err != nil {
		return nil, err
	}

	var primary *string
	for _, email := range identity.Emails {
		if email.Primary {
			primary = &email.Email
		}
	}

	return &database.Account{
		ID:                     database.CreateID(database.AccountKey),
		Type:                   "internal",
		UserID:                 row.ID,
		Email:                  primary,
		Name:                   &identity.User.Name,
		Password:               hash,
		PasswordAlg:            algorithm,
		PasswordChangeRequired: row.PasswordChangeRequired,
		CreatedAt:              created,
	}, nil
}

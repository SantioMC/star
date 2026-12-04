package cryptography

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/password"
	"golang.org/x/crypto/bcrypt"
)

var ErrHashingBusy = fiber.NewError(503, "The server is busy, please try again in a moment")

type PasswordHasher interface {
	Algorithm() password.Algorithm
	Hash(ctx context.Context, value string) (string, error)
	Verify(ctx context.Context, value string, hash string) (bool, error)
	SimulateVerify(ctx context.Context, value string) error
	NeedsRehash(hash string) bool
}

type algorithmHasher interface {
	Algorithm() password.Algorithm
	Hash(value string) (string, error)
	Verify(value string, hash string) bool
	NeedsRehash(hash string) bool
}

var dummyHashes sync.Map

var hashingSlots = make(chan struct{}, max(2, runtime.GOMAXPROCS(0)/4))

type configuredHasher struct {
	algorithmHasher
}

func NewPasswordHasher(algorithm password.Algorithm) PasswordHasher {
	return configuredHasher{newAlgorithmHasher(algorithm)}
}

func newAlgorithmHasher(algorithm password.Algorithm) algorithmHasher {
	if algorithm == password.AlgorithmBcrypt {
		return bcryptHasher{cost: 12}
	}

	return argon2idHasher{
		memory:      64 * 1024,
		iterations:  3,
		parallelism: 4,
		saltLength:  16,
		keyLength:   32,
	}
}

func InferAlgorithm(value string) (password.Algorithm, bool) {
	if strings.HasPrefix(value, "$argon2id$") {
		return password.AlgorithmArgon2Id, true
	}

	for _, prefix := range []string{"$2a$", "$2b$", "$2y$"} {
		if strings.HasPrefix(value, prefix) {
			return password.AlgorithmBcrypt, true
		}
	}

	return "", false
}

func ValidateImportedHash(hash string) (password.Algorithm, error) {
	algorithm, ok := InferAlgorithm(hash)
	if !ok {
		return "", errors.New("password hash must be an argon2id or bcrypt hash")
	}

	if algorithm == password.AlgorithmBcrypt {
		return algorithm, validateImportedBcrypt(hash)
	}

	return algorithm, validateImportedArgon2id(hash)
}

func validateImportedBcrypt(hash string) error {
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil || len(hash) != 60 {
		return errors.New("password hash is not a valid bcrypt hash")
	}

	if cost > 16 {
		return errors.New("bcrypt cost must be at most 16")
	}

	return nil
}

func validateImportedArgon2id(hash string) error {
	parsed, err := parseArgon2id(hash)
	if err != nil {
		return fmt.Errorf("password hash is not a valid argon2id hash: %w", err)
	}

	if parsed.memory < 1024 || parsed.memory > 256*1024 {
		return errors.New("argon2id memory must be between 1024 and 262144 KiB")
	}

	if parsed.iterations < 1 || parsed.iterations > 10 {
		return errors.New("argon2id iterations must be between 1 and 10")
	}

	if parsed.parallelism < 1 || parsed.parallelism > 16 {
		return errors.New("argon2id parallelism must be between 1 and 16")
	}

	if len(parsed.salt) < 8 || len(parsed.key) < 16 {
		return errors.New("argon2id salt must be at least 8 bytes and the key at least 16 bytes")
	}

	return nil
}

func acquireHashingSlot(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	select {
	case hashingSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		slog.Warn("timed out waiting for a password hashing slot", "slots", cap(hashingSlots), "err", ctx.Err())
		return ErrHashingBusy
	}
}

func (h configuredHasher) Hash(ctx context.Context, value string) (string, error) {
	if err := acquireHashingSlot(ctx); err != nil {
		return "", err
	}

	defer func() { <-hashingSlots }()
	return h.algorithmHasher.Hash(value)
}

func (h configuredHasher) Verify(ctx context.Context, value string, hash string) (bool, error) {
	algorithm, ok := InferAlgorithm(hash)
	if !ok {
		slog.Error("unable to infer password hash algorithm")
		return false, nil
	}

	hasher := h.algorithmHasher
	if algorithm != h.Algorithm() {
		hasher = newAlgorithmHasher(algorithm)
	}

	if err := acquireHashingSlot(ctx); err != nil {
		return false, err
	}

	defer func() { <-hashingSlots }()
	return hasher.Verify(value, hash), nil
}

func (h configuredHasher) SimulateVerify(ctx context.Context, value string) error {
	dummy, _ := dummyHashes.LoadOrStore(h.Algorithm(), sync.OnceValue(func() string {
		hash, _ := h.algorithmHasher.Hash(CreateSecureString(32))
		return hash
	}))

	_, err := h.Verify(ctx, value, dummy.(func() string)())
	return err
}

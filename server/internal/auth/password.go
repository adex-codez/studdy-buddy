package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

var ErrInvalidPasswordHash = errors.New("invalid password hash")

// PasswordHasher hashes and verifies passwords with argon2id. The zero value
// is not usable; construct it with DefaultPasswordHasher.
type PasswordHasher struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

func DefaultPasswordHasher() PasswordHasher {
	return PasswordHasher{
		Memory:      64 * 1024,
		Iterations:  3,
		Parallelism: 2,
		SaltLength:  16,
		KeyLength:   32,
	}
}

func (h PasswordHasher) Hash(password string) (string, error) {
	salt := make([]byte, h.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}

	key := argon2.IDKey([]byte(password), salt, h.Iterations, h.Memory, h.Parallelism, h.KeyLength)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		h.Memory,
		h.Iterations,
		h.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify reports whether password matches encoded. A malformed hash is an
// error, not a mismatch, so a corrupted row is visible instead of locking a
// user out silently.
func (h PasswordHasher) Verify(encoded, password string) (bool, error) {
	params, salt, key, err := decodePasswordHash(encoded)
	if err != nil {
		return false, err
	}

	other := argon2.IDKey([]byte(password), salt, params.Iterations, params.Memory, params.Parallelism, uint32(len(key)))

	return subtle.ConstantTimeCompare(key, other) == 1, nil
}

func decodePasswordHash(encoded string) (PasswordHasher, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return PasswordHasher{}, nil, nil, ErrInvalidPasswordHash
	}

	version, err := strconv.Atoi(strings.TrimPrefix(parts[2], "v="))
	if err != nil || version != argon2.Version {
		return PasswordHasher{}, nil, nil, ErrInvalidPasswordHash
	}

	params, err := parsePasswordParams(parts[3])
	if err != nil {
		return PasswordHasher{}, nil, nil, err
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return PasswordHasher{}, nil, nil, ErrInvalidPasswordHash
	}

	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return PasswordHasher{}, nil, nil, ErrInvalidPasswordHash
	}

	params.SaltLength = uint32(len(salt))
	params.KeyLength = uint32(len(key))

	return params, salt, key, nil
}

func parsePasswordParams(value string) (PasswordHasher, error) {
	var params PasswordHasher
	seen := 0

	for _, field := range strings.Split(value, ",") {
		name, raw, found := strings.Cut(field, "=")
		if !found {
			return PasswordHasher{}, ErrInvalidPasswordHash
		}

		parsed, err := strconv.ParseUint(raw, 10, 32)
		if err != nil {
			return PasswordHasher{}, ErrInvalidPasswordHash
		}

		switch name {
		case "m":
			params.Memory = uint32(parsed)
			seen++
		case "t":
			params.Iterations = uint32(parsed)
			seen++
		case "p":
			if parsed > 255 {
				return PasswordHasher{}, ErrInvalidPasswordHash
			}
			params.Parallelism = uint8(parsed)
			seen++
		}
	}

	if seen != 3 || params.Memory == 0 || params.Iterations == 0 || params.Parallelism == 0 {
		return PasswordHasher{}, ErrInvalidPasswordHash
	}

	return params, nil
}

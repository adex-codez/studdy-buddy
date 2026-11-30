package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	hasher := DefaultPasswordHasher()

	encoded, err := hasher.Hash("correct horse battery staple")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	ok, err := hasher.Verify(encoded, "correct horse battery staple")
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if !ok {
		t.Fatal("Verify() = false, want true for the original password")
	}
}

func TestPasswordHashRejectsWrongPassword(t *testing.T) {
	hasher := DefaultPasswordHasher()

	encoded, err := hasher.Hash("correct horse battery staple")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	ok, err := hasher.Verify(encoded, "incorrect horse battery staple")
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if ok {
		t.Fatal("Verify() = true, want false for a different password")
	}
}

func TestPasswordHashUsesFreshSalt(t *testing.T) {
	hasher := DefaultPasswordHasher()

	first, err := hasher.Hash("same password")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	second, err := hasher.Hash("same password")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	if first == second {
		t.Fatal("two hashes of the same password are identical, want a fresh salt")
	}
}

func TestPasswordHashIsArgon2idPHC(t *testing.T) {
	hasher := DefaultPasswordHasher()

	encoded, err := hasher.Hash("password")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	for _, prefix := range []string{"$argon2id$v=19$m=65536,t=3,p=2$"} {
		if !strings.HasPrefix(encoded, prefix) {
			t.Fatalf("hash %q does not start with %q", encoded, prefix)
		}
	}
}

func TestPasswordVerifyRejectsMalformedHash(t *testing.T) {
	hasher := DefaultPasswordHasher()

	for _, encoded := range []string{
		"",
		"plain text",
		"$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$a2V5",
		"$argon2id$v=19$m=0,t=3,p=2$c2FsdA$a2V5",
		"$argon2id$v=19$m=65536,t=3,p=0$c2FsdA$a2V5",
		"$argon2id$v=18$m=65536,t=3,p=2$c2FsdA$a2V5",
		"$argon2id$v=19$m=65536,t=3,p=2$not base64$a2V5",
	} {
		if _, err := hasher.Verify(encoded, "password"); !errors.Is(err, ErrInvalidPasswordHash) {
			t.Errorf("Verify(%q) error = %v, want ErrInvalidPasswordHash", encoded, err)
		}
	}
}

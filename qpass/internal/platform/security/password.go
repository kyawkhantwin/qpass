package security

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

type Passwords struct {
	slots       chan struct{}
	memory      uint32
	iterations  uint32
	parallelism uint8
}

func NewPasswords(memory, iterations uint32, parallelism uint8, concurrency int) *Passwords {
	return &Passwords{make(chan struct{}, concurrency), memory, iterations, parallelism}
}

func ValidPassword(password string) bool {
	return len(password) <= 512 && utf8.ValidString(password) && utf8.RuneCountInString(password) >= 12 && utf8.RuneCountInString(password) <= 128
}

func (p *Passwords) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := p.derive(ctx, password, salt, p.memory, p.iterations, p.parallelism)
	if err != nil {
		return "", err
	}
	encode := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", p.memory, p.iterations, p.parallelism, encode(salt), encode(key)), nil
}

func (p *Passwords) Verify(ctx context.Context, password, encoded string) (bool, error) {
	memory, iterations, parallelism, salt, expected, err := parseHash(encoded)
	if err != nil {
		return false, err
	}
	actual, err := p.derive(ctx, password, salt, memory, iterations, parallelism)
	return err == nil && subtle.ConstantTimeCompare(actual, expected) == 1, err
}

func ValidateHash(encoded string) error {
	_, _, _, _, _, err := parseHash(encoded)
	return err
}

func parseHash(encoded string) (memory, iterations uint32, parallelism uint8, salt, expected []byte, err error) {
	invalid := errors.New("invalid Argon2id hash")
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		err = invalid
		return
	}
	n, scanErr := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism)
	if n != 3 || scanErr != nil || parts[3] != fmt.Sprintf("m=%d,t=%d,p=%d", memory, iterations, parallelism) ||
		memory < 19456 || memory > 65536 || iterations < 2 || iterations > 6 || parallelism < 1 || parallelism > 4 {
		err = invalid
		return
	}
	decode := base64.RawStdEncoding.Strict().DecodeString
	salt, saltErr := decode(parts[4])
	expected, keyErr := decode(parts[5])
	if saltErr != nil || keyErr != nil || len(salt) != 16 || len(expected) != 32 {
		err = invalid
	}
	return
}

func (p *Passwords) derive(ctx context.Context, password string, salt []byte, memory, iterations uint32, parallelism uint8) ([]byte, error) {
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, 32), nil
}

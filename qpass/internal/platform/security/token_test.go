package security

import (
	"bytes"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"qpass/internal/shared/identity"
)

func TestAccessToken(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	tokens := Tokens{Key: bytes.Repeat([]byte{1}, 32), Issuer: "issuer", Audience: "audience", Now: func() time.Time { return now }}
	p := identity.Principal{Subject: uuid.NewString(), ActorType: "USER", Role: identity.Operator, BranchID: uuid.NewString(), Version: 1}
	raw, err := tokens.Issue(p, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got, err := tokens.Parse(raw)
	if err != nil || got.Subject != p.Subject || got.BranchID != p.BranchID {
		t.Fatalf("valid token: %v", err)
	}

	for _, tc := range []struct {
		name   string
		change func(*Tokens)
	}{
		{"expired", func(t *Tokens) { t.Now = func() time.Time { return now.Add(time.Minute) } }},
		{"wrong audience", func(t *Tokens) { t.Audience = "other" }},
		{"wrong issuer", func(t *Tokens) { t.Issuer = "other" }},
		{"wrong signature", func(t *Tokens) { t.Key = bytes.Repeat([]byte{2}, 32) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := tokens
			tc.change(&other)
			if _, err := other.Parse(raw); err == nil {
				t.Fatal("accepted invalid token")
			}
		})
	}
	parsed, _, err := new(jwt.Parser).ParseUnverified(raw, &claims{})
	if err != nil {
		t.Fatal(err)
	}
	unexpected, err := jwt.NewWithClaims(jwt.SigningMethodHS384, parsed.Claims).SignedString(tokens.Key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tokens.Parse(unexpected); err == nil {
		t.Fatal("accepted unsupported signing method")
	}
}

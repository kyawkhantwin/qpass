package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"qpass/internal/shared/identity"
)

type Tokens struct {
	Key              []byte
	Issuer, Audience string
	Now              func() time.Time
}

type claims struct {
	jwt.RegisteredClaims
	ActorType      string `json:"actor_type"`
	Role           string `json:"role,omitempty"`
	Branch         string `json:"branch_id,omitempty"`
	DeviceType     string `json:"device_type,omitempty"`
	Version        int    `json:"token_version,omitempty"`
	DeviceRevision string `json:"device_revision,omitempty"`
}

func (t Tokens) Issue(p identity.Principal, ttl time.Duration) (string, error) {
	now := t.Now()
	c := claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: p.Subject, Issuer: t.Issuer, Audience: jwt.ClaimStrings{t.Audience},
			ID: uuid.NewString(), IssuedAt: jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		ActorType: p.ActorType, Role: p.Role, Branch: p.BranchID, Version: p.Version, DeviceType: p.DeviceType, DeviceRevision: p.DeviceRevision,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.Key)
}

func (t Tokens) Parse(value string) (identity.Principal, error) {
	var c claims
	_, err := jwt.ParseWithClaims(value, &c, func(*jwt.Token) (any, error) {
		return t.Key, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(t.Issuer), jwt.WithAudience(t.Audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(t.Now))
	if err != nil {
		return identity.Principal{}, err
	}
	if c.NotBefore == nil || c.IssuedAt == nil || c.Subject == "" || !validUUID(c.ID) ||
		(c.Branch != "" && !validUUID(c.Branch)) || !validActor(c) {
		return identity.Principal{}, errors.New("invalid access token claims")
	}
	return identity.Principal{
		Subject: c.Subject, ActorType: c.ActorType, Role: c.Role, DeviceType: c.DeviceType,
		BranchID: c.Branch, Version: c.Version, ExpiresAt: c.ExpiresAt.Time, DeviceRevision: c.DeviceRevision,
	}, nil
}

func validActor(c claims) bool {
	switch c.ActorType {
	case "USER":
		return validUUID(c.Subject) && c.Version > 0 && c.DeviceType == "" && c.DeviceRevision == "" &&
			((c.Role == identity.SuperAdmin && c.Branch == "") ||
				((c.Role == identity.Admin || c.Role == identity.Operator) && c.Branch != ""))
	case "DEVICE":
		return c.Version == 0 && c.Role == "" && c.Branch != "" && len(c.DeviceRevision) == 43 &&
			(c.DeviceType == identity.Kiosk || c.DeviceType == identity.TV)
	default:
		return false
	}
}

func (t Tokens) DeviceRevision(hash string) string {
	mac := hmac.New(sha256.New, t.Key)
	_, _ = mac.Write([]byte("qms-device-revision\x00" + hash))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func validUUID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id != uuid.Nil && s == id.String()
}

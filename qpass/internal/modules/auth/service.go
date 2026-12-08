package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"qpass/internal/platform/security"
	"qpass/internal/shared/identity"
)

var ErrCredentials = errors.New("invalid credentials")
var ErrUnauthorized = errors.New("unauthorized")

type Account struct {
	Principal    identity.Principal
	PasswordHash string
	Active       bool
}

type Repository interface {
	ByUsername(context.Context, string) (Account, error)
	ByID(context.Context, string) (Account, error)
	BranchActive(context.Context, string) (bool, error)
	ChangePassword(context.Context, string, int, string) (bool, error)
	Revoke(context.Context, string, int) (bool, error)
}

type Device struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Branch string `json:"branch_id"`
	Hash   string `json:"secret_hash"`
	Active bool   `json:"is_active"`
}

type Service struct {
	repo               Repository
	passwords          *security.Passwords
	tokens             security.Tokens
	devices            map[string]Device
	dummy              string
	userTTL, deviceTTL time.Duration
	deviceRefreshTTL   time.Duration
}

func New(ctx context.Context, repo Repository, passwords *security.Passwords, tokens security.Tokens, path string, userTTL, deviceTTL, deviceRefreshTTL time.Duration) (*Service, error) {
	devices, err := loadDevices(path)
	if err != nil {
		return nil, err
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	dummy, err := passwords.Hash(ctx, base64.RawStdEncoding.EncodeToString(random))
	if err != nil {
		return nil, err
	}
	return &Service{repo, passwords, tokens, devices, dummy, userTTL, deviceTTL, deviceRefreshTTL}, nil
}

func loadDevices(path string) (map[string]Device, error) {
	devices := make(map[string]Device)
	if path == "" {
		return devices, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open device credentials file")
	}
	defer f.Close()
	const max = 1 << 20
	contents, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || len(contents) > max {
		return nil, errors.New("cannot read device credentials file")
	}
	var config struct {
		Devices []Device `json:"devices"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(contents)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&config) != nil || decoder.Decode(new(any)) != io.EOF || config.Devices == nil {
		return nil, errors.New("invalid device credentials file")
	}
	for _, d := range config.Devices {
		branch, err := uuid.Parse(d.Branch)
		_, duplicate := devices[d.ID]
		if err != nil || branch == uuid.Nil || len(d.ID) == 0 || len(d.ID) > 128 ||
			strings.TrimSpace(d.ID) != d.ID || duplicate || (d.Type != identity.Kiosk && d.Type != identity.TV) ||
			security.ValidateHash(d.Hash) != nil {
			return nil, errors.New("invalid or duplicate device credentials")
		}
		d.Branch = branch.String()
		devices[d.ID] = d
	}
	return devices, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (identity.Principal, string, error) {
	account, err := s.repo.ByUsername(ctx, strings.ToLower(strings.TrimSpace(username)))
	if err != nil {
		return identity.Principal{}, "", err
	}
	hash := account.PasswordHash
	if hash == "" {
		hash = s.dummy
	}
	valid, err := s.passwords.Verify(ctx, password, hash)
	if err != nil {
		return identity.Principal{}, "", err
	}
	if !valid || !account.Active {
		return identity.Principal{}, "", ErrCredentials
	}
	token, err := s.tokens.Issue(account.Principal, s.userTTL)
	return account.Principal, token, err
}

func (s *Service) DeviceLogin(ctx context.Context, id, secret string) (identity.Principal, string, error) {
	device := s.devices[id]
	hash := device.Hash
	if hash == "" {
		hash = s.dummy
	}
	valid, err := s.passwords.Verify(ctx, secret, hash)
	if err != nil {
		return identity.Principal{}, "", err
	}
	if !valid || !device.Active {
		return identity.Principal{}, "", ErrCredentials
	}
	active, err := s.repo.BranchActive(ctx, device.Branch)
	if err != nil {
		return identity.Principal{}, "", err
	}
	if !active {
		return identity.Principal{}, "", ErrCredentials
	}
	p := identity.Principal{Subject: id, ActorType: "DEVICE", DeviceType: device.Type, BranchID: device.Branch, DeviceRevision: s.tokens.DeviceRevision(device.Hash)}
	token, err := s.tokens.Issue(p, s.deviceTTL)
	return p, token, err
}

func (s *Service) Authenticate(ctx context.Context, token string) (identity.Principal, error) {
	p, err := s.tokens.Parse(token)
	if err != nil {
		return p, errors.Join(ErrUnauthorized, err)
	}
	if err := s.VerifyPrincipal(ctx, p); err != nil {
		return p, err
	}
	return p, nil
}

// VerifyPrincipal re-checks current account or device authorization against authoritative state.
func (s *Service) VerifyPrincipal(ctx context.Context, p identity.Principal) error {
	if !p.ExpiresAt.IsZero() && !time.Now().Before(p.ExpiresAt) {
		return ErrUnauthorized
	}
	if p.ActorType == "USER" {
		account, err := s.repo.ByID(ctx, p.Subject)
		if err != nil {
			return err
		}
		if !account.Active || p.Version != account.Principal.Version || p.Role != account.Principal.Role ||
			p.BranchID != account.Principal.BranchID {
			return ErrUnauthorized
		}
		return nil
	}
	d, configured := s.devices[p.Subject]
	if !configured && p.DeviceType == identity.TV {
		repo, ok := s.repo.(Postgres)
		id, err := uuid.Parse(p.Subject)
		if !ok || err != nil {
			return ErrUnauthorized
		}
		err = repo.DB.QueryRow(ctx, `SELECT d.code_hash FROM paired_displays d JOIN branches b ON b.id = d.branch_id
			WHERE d.id = $1 AND d.branch_id::text = $2 AND d.paired_at IS NOT NULL AND b.is_active`,
			id.String(), p.BranchID).Scan(&d.Hash)
		if err != nil || p.DeviceRevision != s.tokens.DeviceRevision(d.Hash) {
			return ErrUnauthorized
		}
		return nil
	}
	if !d.Active || d.Branch != p.BranchID || d.Type != p.DeviceType || p.DeviceRevision != s.tokens.DeviceRevision(d.Hash) {
		return ErrUnauthorized
	}
	active, err := s.repo.BranchActive(ctx, p.BranchID)
	if err != nil {
		return err
	}
	if !active {
		return ErrUnauthorized
	}
	return nil
}

func (s *Service) ChangePassword(ctx context.Context, p identity.Principal, old, newPassword string) error {
	account, err := s.repo.ByID(ctx, p.Subject)
	if err != nil {
		return err
	}
	if !account.Active || account.Principal.Version != p.Version {
		return ErrUnauthorized
	}
	valid, err := s.passwords.Verify(ctx, old, account.PasswordHash)
	if err != nil {
		return err
	}
	if !valid {
		return ErrCredentials
	}
	hash, err := s.passwords.Hash(ctx, newPassword)
	if err != nil {
		return err
	}
	changed, err := s.repo.ChangePassword(ctx, p.Subject, p.Version, hash)
	if err == nil && !changed {
		return ErrUnauthorized
	}
	return err
}

func (s *Service) LogoutAll(ctx context.Context, p identity.Principal) error {
	changed, err := s.repo.Revoke(ctx, p.Subject, p.Version)
	if err == nil && !changed {
		return ErrUnauthorized
	}
	return err
}

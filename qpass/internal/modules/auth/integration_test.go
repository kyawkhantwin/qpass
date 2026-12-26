package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/modules/branch"
	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/security"
)

func TestAuthenticationPostgres(t *testing.T) {
	dsn := os.Getenv("QPASS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("QPASS_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := pgx.Identifier{"qpass_auth_" + strings.ReplaceAll(uuid.NewString(), "-", "")}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrations, err := filepath.Glob("../../../migrations/qms/*.sql")
	if err != nil || len(migrations) == 0 {
		t.Fatalf("migration files: %v, %v", migrations, err)
	}
	for _, path := range migrations {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		up, _, ok := strings.Cut(string(body), "-- +goose Down")
		if !ok {
			t.Fatalf("missing migration boundary in %s", path)
		}
		if _, err := db.Exec(ctx, up); err != nil {
			t.Fatal(err)
		}
	}
	passwords := security.NewPasswords(19456, 2, 1, 2)
	const password = "test password fixture only"
	hash, err := passwords.Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	branchID, user := uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, "INSERT INTO branches(id,code,name,timezone) VALUES($1,'TEST','Test','UTC')", branchID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO users(id,branch_id,username,display_name,password_hash,role) VALUES($1,$2,'operator','Operator',$3,'OPERATOR')", user, branchID, hash); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "devices.json")
	data, err := json.Marshal(map[string]any{"devices": []Device{{ID: "tv-test", Type: "TV", Branch: branchID, Hash: hash, Active: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	tokens := security.Tokens{Key: bytes.Repeat([]byte{1}, 32), Issuer: "test", Audience: "test", Now: time.Now}
	service, err := New(ctx, Postgres{DB: db}, passwords, tokens, path, time.Minute, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	guard := Register(mux, service, logger, 3*time.Second, 1024, true)
	branch.Register(mux, guard.Require, branch.Service{Repo: branch.Postgres{DB: db}}, logger, 1024)
	handler := httpapi.Middleware(mux, logger)
	request := func(method, path, token string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("X-Request-ID") == "" {
			t.Fatalf("%s: got %d, want %d: %s", path, w.Code, want, w.Body)
		}
		return w
	}
	tokenFrom := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		var payload struct {
			Data struct {
				Token string `json:"access_token"`
			}
		}
		if json.Unmarshal(w.Body.Bytes(), &payload) != nil || payload.Data.Token == "" {
			t.Fatal("missing access token")
		}
		return payload.Data.Token
	}
	request("GET", "/api/v1/auth/me", "", nil, 401)
	login := map[string]string{"username": " Operator ", "password": password}
	request("POST", "/api/v1/auth/login", "", map[string]string{"username": "missing", "password": password}, 401)
	request("POST", "/api/v1/auth/login", "", map[string]string{"username": "operator", "password": password, "role": "SUPER_ADMIN"}, 400)
	loginResponse := request("POST", "/api/v1/auth/login", "", login, 200)
	token := tokenFrom(loginResponse)
	var refreshPayload struct {
		Data struct {
			Token string `json:"refresh_token"`
		}
	}
	if json.Unmarshal(loginResponse.Body.Bytes(), &refreshPayload) != nil || refreshPayload.Data.Token == "" {
		t.Fatal("missing refresh token")
	}
	refresh := map[string]string{"refresh_token": refreshPayload.Data.Token}
	renewed := tokenFrom(request("POST", "/api/v1/auth/refresh", "", refresh, 200))
	request("GET", "/api/v1/auth/me", renewed, nil, 200)
	request("GET", "/api/v1/auth/me", refreshPayload.Data.Token, nil, 401)
	request("POST", "/api/v1/auth/revoke-refresh", "", refresh, 200)
	request("POST", "/api/v1/auth/refresh", "", refresh, 401)
	request("GET", "/api/v1/auth/me", token, nil, 200)
	request("GET", "/api/v1/admin/branches", token, nil, 403)
	request("POST", "/api/v1/auth/logout-all", token, nil, 200)
	request("GET", "/api/v1/auth/me", token, nil, 401)
	newToken := tokenFrom(request("POST", "/api/v1/auth/login", "", login, 200))
	request("POST", "/api/v1/auth/change-password", newToken, map[string]string{"current_password": password, "new_password": "new fixture password"}, 200)
	request("GET", "/api/v1/auth/me", newToken, nil, 401)
	deviceLogin := request("POST", "/api/v1/auth/device/login", "", map[string]string{"device_id": "tv-test", "secret": password}, 200)
	tv := tokenFrom(deviceLogin)
	var deviceRefreshPayload struct {
		Data struct {
			Token   string `json:"refresh_token"`
			Expires int    `json:"refresh_expires_in"`
		}
	}
	if json.Unmarshal(deviceLogin.Body.Bytes(), &deviceRefreshPayload) != nil ||
		deviceRefreshPayload.Data.Token == "" || deviceRefreshPayload.Data.Expires <= 0 {
		t.Fatal("missing device refresh token")
	}
	deviceRefresh := map[string]string{"refresh_token": deviceRefreshPayload.Data.Token}
	renewedTV := tokenFrom(request("POST", "/api/v1/auth/device/refresh", "", deviceRefresh, 200))
	request("GET", "/api/v1/auth/me", renewedTV, nil, 200)
	request("GET", "/api/v1/auth/me", tv, nil, 200)
	request("POST", "/api/v1/auth/logout-all", tv, nil, 403)
	pairCode := strings.Repeat("ab", 24)
	if _, err := db.Exec(ctx, `INSERT INTO paired_displays(id, branch_id, name, code_hash, expires_at)
		VALUES($1, $2, 'TV', $3, now() + interval '10 minutes')`, uuid.NewString(), branchID, pairingHash(pairCode)); err != nil {
		t.Fatal(err)
	}
	pairLogin := request("POST", "/api/v1/auth/display/pair", "", map[string]string{"code": pairCode}, 200)
	if json.Unmarshal(pairLogin.Body.Bytes(), &deviceRefreshPayload) != nil ||
		deviceRefreshPayload.Data.Token == "" || deviceRefreshPayload.Data.Expires <= 0 {
		t.Fatal("missing paired display refresh token")
	}
	pairRefresh := map[string]string{"refresh_token": deviceRefreshPayload.Data.Token}
	request("GET", "/api/v1/auth/me", tokenFrom(request("POST", "/api/v1/auth/device/refresh", "", pairRefresh, 200)), nil, 200)
	if _, err := db.Exec(ctx, "UPDATE branches SET is_active=false WHERE id=$1", branchID); err != nil {
		t.Fatal(err)
	}
	request("GET", "/api/v1/auth/me", tv, nil, 401)
	request("POST", "/api/v1/auth/device/refresh", "", deviceRefresh, 401)
	request("POST", "/api/v1/auth/device/refresh", "", pairRefresh, 401)
	request("POST", "/api/v1/auth/login", "", map[string]string{"username": "operator", "password": "bad"}, 401)
	request("POST", "/api/v1/auth/login", "", login, 429)

	superID := uuid.NewString()
	if _, err := db.Exec(ctx, "INSERT INTO users(id,username,display_name,password_hash,role) VALUES($1,'root-admin','Root',$2,'SUPER_ADMIN')", superID, hash); err != nil {
		t.Fatal(err)
	}
	_, superToken, err := service.Login(ctx, "root-admin", password)
	if err != nil {
		t.Fatal(err)
	}
	path = "/api/v1/admin/branches"
	request("GET", path, superToken, nil, 200)
	request("POST", path, superToken, map[string]string{"code": " TEST ", "name": "Duplicate", "timezone": "UTC"}, 409)
	request("POST", path, superToken, map[string]string{"code": "NEW", "name": "New", "timezone": "Invalid/Zone"}, 422)
	created := request("POST", path, superToken, map[string]string{"code": "NEW", "name": "New", "timezone": "Asia/Yangon"}, 201)
	var result struct{ Data branch.Branch }
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.Data.ID == "" {
		t.Fatal("missing branch ID", err)
	}
	path += "/" + result.Data.ID
	request("PATCH", path, superToken, map[string]string{"name": "Renamed"}, 200)
	request("GET", path, superToken, nil, 200)
	request("PATCH", path+"/status", superToken, map[string]bool{"is_active": false}, 200)
	request("PATCH", path+"/status", superToken, map[string]bool{"is_active": true}, 200)
	var serviceID string
	if err := db.QueryRow(ctx, "INSERT INTO services(branch_id,name,prefix) VALUES($1,'Test','A') RETURNING id::text", result.Data.ID).Scan(&serviceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO queue_tickets(branch_id,original_service_id,service_id,request_id,creator_type,creator_subject,ticket_number,sequence_number,business_date)
		VALUES($1,$2,$2,gen_random_uuid(),'USER',$3,'A001',1,current_date)`, result.Data.ID, serviceID, superID); err != nil {
		t.Fatal(err)
	}
	request("PATCH", path+"/status", superToken, map[string]bool{"is_active": false}, 409)
}

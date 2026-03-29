package authservice

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"expense_tracker/internal/gen/authapi"
	"expense_tracker/internal/gen/authdb"
	"expense_tracker/internal/platform/jwtx"
	"expense_tracker/internal/platform/middleware"
	"expense_tracker/internal/platform/password"
)

func TestAuthAPI_RegisterAndMe(t *testing.T) {
	store := newAuthMockStore()
	handler := newAuthHandler(store)

	registerBody := map[string]any{
		"email":    "student@example.com",
		"password": "123456",
	}
	payload, _ := json.Marshal(registerBody)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/register", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("register status: got %d want %d body=%s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var authResp struct {
		Token string `json:"token"`
		User  struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&authResp); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	if authResp.Token == "" {
		t.Fatalf("expected jwt token")
	}

	meReq := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+authResp.Token)
	meRec := httptest.NewRecorder()
	handler.ServeHTTP(meRec, meReq)

	if meRec.Code != http.StatusOK {
		t.Fatalf("me status: got %d want %d body=%s", meRec.Code, http.StatusOK, meRec.Body.String())
	}
}

func TestAuthAPI_LoginWrongPassword(t *testing.T) {
	store := newAuthMockStore()
	hash, err := password.Hash("good-password")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	userID := uuid.New()
	store.usersByEmail["user@example.com"] = authdb.User{
		ID:           toPgUUIDForAuth(userID),
		Email:        "user@example.com",
		PasswordHash: hash,
		CreatedAt:    toPgTimeForAuth(time.Now()),
	}
	store.usersByID[userID.String()] = store.usersByEmail["user@example.com"]

	handler := newAuthHandler(store)

	body, _ := json.Marshal(map[string]any{
		"email":    "user@example.com",
		"password": "wrong-password",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login status: got %d want %d body=%s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

func newAuthHandler(store authdb.Querier) http.Handler {
	tokens := jwtx.NewManager("test-secret", time.Hour)
	srv := NewServer(store, tokens, slog.New(slog.NewTextHandler(io.Discard, nil)))

	r := chi.NewRouter()
	r.Use(middleware.AttachJWTIfPresent(tokens))
	authapi.HandlerFromMux(authapi.NewStrictHandler(srv, nil), r)
	return r
}

type authMockStore struct {
	usersByEmail map[string]authdb.User
	usersByID    map[string]authdb.User
}

func newAuthMockStore() *authMockStore {
	return &authMockStore{
		usersByEmail: map[string]authdb.User{},
		usersByID:    map[string]authdb.User{},
	}
}

func (m *authMockStore) CreateUser(_ context.Context, arg authdb.CreateUserParams) (authdb.User, error) {
	if _, exists := m.usersByEmail[arg.Email]; exists {
		return authdb.User{}, &pgconn.PgError{Code: "23505"}
	}

	id := uuid.New()
	user := authdb.User{
		ID:           toPgUUIDForAuth(id),
		Email:        arg.Email,
		PasswordHash: arg.PasswordHash,
		CreatedAt:    toPgTimeForAuth(time.Now()),
	}

	m.usersByEmail[arg.Email] = user
	m.usersByID[id.String()] = user
	return user, nil
}

func (m *authMockStore) GetUserByEmail(_ context.Context, email string) (authdb.User, error) {
	user, ok := m.usersByEmail[email]
	if !ok {
		return authdb.User{}, pgx.ErrNoRows
	}
	return user, nil
}

func (m *authMockStore) GetUserByID(_ context.Context, id pgtype.UUID) (authdb.User, error) {
	userID, err := uuid.FromBytes(id.Bytes[:])
	if err != nil {
		return authdb.User{}, err
	}

	user, ok := m.usersByID[userID.String()]
	if !ok {
		return authdb.User{}, pgx.ErrNoRows
	}
	return user, nil
}

func toPgUUIDForAuth(id uuid.UUID) pgtype.UUID {
	var out pgtype.UUID
	copy(out.Bytes[:], id[:])
	out.Valid = true
	return out
}

func toPgTimeForAuth(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

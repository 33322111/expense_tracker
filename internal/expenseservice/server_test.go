package expenseservice

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"expense_tracker/internal/gen/expenseapi"
	"expense_tracker/internal/gen/expensedb"
	"expense_tracker/internal/platform/jwtx"
	"expense_tracker/internal/platform/middleware"
)

func TestExpenseAPI_CRUD(t *testing.T) {
	store := newExpenseMockStore()
	handler, token := newExpenseHandler(store)

	createReq, _ := json.Marshal(map[string]any{
		"title":    "Coffee",
		"amount":   250.5,
		"category": "Food",
		"spentAt":  time.Now().UTC().Format(time.RFC3339),
	})
	createHTTP := httptest.NewRequest(http.MethodPost, "/v1/expenses", bytes.NewReader(createReq))
	createHTTP.Header.Set("Content-Type", "application/json")
	createHTTP.Header.Set("Authorization", "Bearer "+token)
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createHTTP)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status: got %d want %d body=%s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.ID == "" {
		t.Fatalf("expected created id")
	}

	listHTTP := httptest.NewRequest(http.MethodGet, "/v1/expenses", nil)
	listHTTP.Header.Set("Authorization", "Bearer "+token)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listHTTP)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status: got %d want %d body=%s", listRec.Code, http.StatusOK, listRec.Body.String())
	}

	patchReq, _ := json.Marshal(map[string]any{
		"title": "Latte",
	})
	patchHTTP := httptest.NewRequest(http.MethodPatch, "/v1/expenses/"+created.ID, bytes.NewReader(patchReq))
	patchHTTP.Header.Set("Content-Type", "application/json")
	patchHTTP.Header.Set("Authorization", "Bearer "+token)
	patchRec := httptest.NewRecorder()
	handler.ServeHTTP(patchRec, patchHTTP)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch status: got %d want %d body=%s", patchRec.Code, http.StatusOK, patchRec.Body.String())
	}

	getHTTP := httptest.NewRequest(http.MethodGet, "/v1/expenses/"+created.ID, nil)
	getHTTP.Header.Set("Authorization", "Bearer "+token)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getHTTP)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status: got %d want %d body=%s", getRec.Code, http.StatusOK, getRec.Body.String())
	}

	var got struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(getRec.Body).Decode(&got); err != nil {
		t.Fatalf("decode get response: %v", err)
	}
	if got.Title != "Latte" {
		t.Fatalf("expected title Latte, got %s", got.Title)
	}

	delHTTP := httptest.NewRequest(http.MethodDelete, "/v1/expenses/"+created.ID, nil)
	delHTTP.Header.Set("Authorization", "Bearer "+token)
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delHTTP)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete status: got %d want %d body=%s", delRec.Code, http.StatusNoContent, delRec.Body.String())
	}
}

func newExpenseHandler(store expensedb.Querier) (http.Handler, string) {
	tokens := jwtx.NewManager("test-secret", time.Hour)
	userID := uuid.New()
	token, _ := tokens.Generate(userID, "u@example.com")

	srv := NewServer(store)
	r := chi.NewRouter()
	r.Use(middleware.RequireJWT(tokens))
	expenseapi.HandlerFromMux(expenseapi.NewStrictHandler(srv, nil), r)
	return r, token
}

type expenseMockStore struct {
	rows map[string]expensedb.Expense
}

func newExpenseMockStore() *expenseMockStore {
	return &expenseMockStore{rows: map[string]expensedb.Expense{}}
}

func (m *expenseMockStore) CreateExpense(_ context.Context, arg expensedb.CreateExpenseParams) (expensedb.Expense, error) {
	id := uuid.New()
	now := toPgTimeForExpense(time.Now())
	row := expensedb.Expense{
		ID:        toPgUUIDForExpense(id),
		UserID:    arg.UserID,
		Title:     arg.Title,
		Amount:    arg.Amount,
		Category:  arg.Category,
		SpentAt:   arg.SpentAt,
		CreatedAt: now,
		UpdatedAt: now,
	}
	m.rows[id.String()] = row
	return row, nil
}

func (m *expenseMockStore) DeleteExpense(_ context.Context, arg expensedb.DeleteExpenseParams) (int64, error) {
	id, err := uuid.FromBytes(arg.ID.Bytes[:])
	if err != nil {
		return 0, err
	}
	row, ok := m.rows[id.String()]
	if !ok {
		return 0, nil
	}
	if row.UserID != arg.UserID {
		return 0, nil
	}

	delete(m.rows, id.String())
	return 1, nil
}

func (m *expenseMockStore) GetExpenseByIDAndUser(_ context.Context, arg expensedb.GetExpenseByIDAndUserParams) (expensedb.Expense, error) {
	id, err := uuid.FromBytes(arg.ID.Bytes[:])
	if err != nil {
		return expensedb.Expense{}, err
	}
	row, ok := m.rows[id.String()]
	if !ok || row.UserID != arg.UserID {
		return expensedb.Expense{}, pgx.ErrNoRows
	}
	return row, nil
}

func (m *expenseMockStore) ListExpensesByUser(_ context.Context, userID pgtype.UUID) ([]expensedb.Expense, error) {
	out := make([]expensedb.Expense, 0)
	for _, row := range m.rows {
		if row.UserID == userID {
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *expenseMockStore) UpdateExpense(_ context.Context, arg expensedb.UpdateExpenseParams) (expensedb.Expense, error) {
	id, err := uuid.FromBytes(arg.ID.Bytes[:])
	if err != nil {
		return expensedb.Expense{}, err
	}
	row, ok := m.rows[id.String()]
	if !ok || row.UserID != arg.UserID {
		return expensedb.Expense{}, pgx.ErrNoRows
	}

	row.Title = arg.Title
	row.Amount = arg.Amount
	row.Category = arg.Category
	row.SpentAt = arg.SpentAt
	row.UpdatedAt = toPgTimeForExpense(time.Now())
	m.rows[id.String()] = row
	return row, nil
}

func toPgUUIDForExpense(id uuid.UUID) pgtype.UUID {
	var out pgtype.UUID
	copy(out.Bytes[:], id[:])
	out.Valid = true
	return out
}

func toPgTimeForExpense(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

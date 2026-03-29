package expenseservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"expense_tracker/internal/gen/expenseapi"
	"expense_tracker/internal/gen/expensedb"
	"expense_tracker/internal/platform/middleware"
)

type Server struct {
	db      expensedb.Querier
	metrics Metrics
}

func NewServer(db expensedb.Querier) *Server {
	return &Server{
		db:      db,
		metrics: noopMetrics{},
	}
}

func (s *Server) SetMetrics(metrics Metrics) {
	if metrics != nil {
		s.metrics = metrics
	}
}

func (s *Server) ListExpenses(ctx context.Context, _ expenseapi.ListExpensesRequestObject) (expenseapi.ListExpensesResponseObject, error) {
	userID, err := userIDFromContext(ctx)
	if err != nil {
		s.metrics.ObserveOperation("list", "unauthorized")
		return expenseapi.ListExpenses401JSONResponse{Error: "unauthorized"}, nil
	}

	rows, err := s.db.ListExpensesByUser(ctx, toPgUUID(userID))
	if err != nil {
		s.metrics.ObserveOperation("list", "internal_error")
		return nil, err
	}

	items := make([]expenseapi.Expense, 0, len(rows))
	for _, row := range rows {
		item, err := toAPIExpense(row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	s.metrics.ObserveOperation("list", "success")
	s.metrics.ObserveListedItems(len(items))
	return expenseapi.ListExpenses200JSONResponse{
		Items: items,
	}, nil
}

func (s *Server) CreateExpense(ctx context.Context, request expenseapi.CreateExpenseRequestObject) (expenseapi.CreateExpenseResponseObject, error) {
	userID, err := userIDFromContext(ctx)
	if err != nil {
		s.metrics.ObserveOperation("create", "unauthorized")
		return expenseapi.CreateExpense401JSONResponse{Error: "unauthorized"}, nil
	}
	if request.Body == nil {
		s.metrics.ObserveOperation("create", "invalid_request")
		return expenseapi.CreateExpense400JSONResponse{Error: "request body is required"}, nil
	}

	input := request.Body
	if err := validateCreate(input.Title, input.Amount, input.Category); err != nil {
		s.metrics.ObserveOperation("create", "invalid_request")
		return expenseapi.CreateExpense400JSONResponse{Error: err.Error()}, nil
	}

	row, err := s.db.CreateExpense(ctx, expensedb.CreateExpenseParams{
		UserID:   toPgUUID(userID),
		Title:    strings.TrimSpace(input.Title),
		Amount:   input.Amount,
		Category: strings.TrimSpace(input.Category),
		SpentAt:  toPgTime(input.SpentAt),
	})
	if err != nil {
		s.metrics.ObserveOperation("create", "internal_error")
		return nil, err
	}

	out, err := toAPIExpense(row)
	if err != nil {
		s.metrics.ObserveOperation("create", "internal_error")
		return nil, err
	}

	s.metrics.ObserveOperation("create", "success")
	s.metrics.ObserveCreatedAmount(out.Amount)
	return expenseapi.CreateExpense201JSONResponse(out), nil
}

func (s *Server) GetExpense(ctx context.Context, request expenseapi.GetExpenseRequestObject) (expenseapi.GetExpenseResponseObject, error) {
	userID, err := userIDFromContext(ctx)
	if err != nil {
		s.metrics.ObserveOperation("get", "unauthorized")
		return expenseapi.GetExpense401JSONResponse{Error: "unauthorized"}, nil
	}

	row, err := s.db.GetExpenseByIDAndUser(ctx, expensedb.GetExpenseByIDAndUserParams{
		ID:     toPgUUID(uuid.UUID(request.Id)),
		UserID: toPgUUID(userID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.metrics.ObserveOperation("get", "not_found")
			return expenseapi.GetExpense404JSONResponse{Error: "expense not found"}, nil
		}
		s.metrics.ObserveOperation("get", "internal_error")
		return nil, err
	}

	out, err := toAPIExpense(row)
	if err != nil {
		s.metrics.ObserveOperation("get", "internal_error")
		return nil, err
	}

	s.metrics.ObserveOperation("get", "success")
	return expenseapi.GetExpense200JSONResponse(out), nil
}

func (s *Server) UpdateExpense(ctx context.Context, request expenseapi.UpdateExpenseRequestObject) (expenseapi.UpdateExpenseResponseObject, error) {
	userID, err := userIDFromContext(ctx)
	if err != nil {
		s.metrics.ObserveOperation("update", "unauthorized")
		return expenseapi.UpdateExpense401JSONResponse{Error: "unauthorized"}, nil
	}
	if request.Body == nil {
		s.metrics.ObserveOperation("update", "invalid_request")
		return expenseapi.UpdateExpense400JSONResponse{Error: "request body is required"}, nil
	}

	current, err := s.db.GetExpenseByIDAndUser(ctx, expensedb.GetExpenseByIDAndUserParams{
		ID:     toPgUUID(uuid.UUID(request.Id)),
		UserID: toPgUUID(userID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.metrics.ObserveOperation("update", "not_found")
			return expenseapi.UpdateExpense404JSONResponse{Error: "expense not found"}, nil
		}
		s.metrics.ObserveOperation("update", "internal_error")
		return nil, err
	}

	title := current.Title
	amount := current.Amount
	category := current.Category
	spentAt := current.SpentAt.Time

	if request.Body.Title != nil {
		title = strings.TrimSpace(*request.Body.Title)
	}
	if request.Body.Amount != nil {
		amount = *request.Body.Amount
	}
	if request.Body.Category != nil {
		category = strings.TrimSpace(*request.Body.Category)
	}
	if request.Body.SpentAt != nil {
		spentAt = request.Body.SpentAt.UTC()
	}

	if err := validateCreate(title, amount, category); err != nil {
		s.metrics.ObserveOperation("update", "invalid_request")
		return expenseapi.UpdateExpense400JSONResponse{Error: err.Error()}, nil
	}

	updated, err := s.db.UpdateExpense(ctx, expensedb.UpdateExpenseParams{
		ID:       toPgUUID(uuid.UUID(request.Id)),
		UserID:   toPgUUID(userID),
		Title:    title,
		Amount:   amount,
		Category: category,
		SpentAt:  toPgTime(spentAt),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.metrics.ObserveOperation("update", "not_found")
			return expenseapi.UpdateExpense404JSONResponse{Error: "expense not found"}, nil
		}
		s.metrics.ObserveOperation("update", "internal_error")
		return nil, err
	}

	out, err := toAPIExpense(updated)
	if err != nil {
		s.metrics.ObserveOperation("update", "internal_error")
		return nil, err
	}

	s.metrics.ObserveOperation("update", "success")
	s.metrics.ObserveUpdatedAmount(out.Amount)
	return expenseapi.UpdateExpense200JSONResponse(out), nil
}

func (s *Server) DeleteExpense(ctx context.Context, request expenseapi.DeleteExpenseRequestObject) (expenseapi.DeleteExpenseResponseObject, error) {
	userID, err := userIDFromContext(ctx)
	if err != nil {
		s.metrics.ObserveOperation("delete", "unauthorized")
		return expenseapi.DeleteExpense401JSONResponse{Error: "unauthorized"}, nil
	}

	affected, err := s.db.DeleteExpense(ctx, expensedb.DeleteExpenseParams{
		ID:     toPgUUID(uuid.UUID(request.Id)),
		UserID: toPgUUID(userID),
	})
	if err != nil {
		s.metrics.ObserveOperation("delete", "internal_error")
		return nil, err
	}
	if affected == 0 {
		s.metrics.ObserveOperation("delete", "not_found")
		return expenseapi.DeleteExpense404JSONResponse{Error: "expense not found"}, nil
	}

	s.metrics.ObserveOperation("delete", "success")
	return expenseapi.DeleteExpense204Response{}, nil
}

func userIDFromContext(ctx context.Context) (uuid.UUID, error) {
	userID, err := middleware.UserIDFromContext(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return userID, nil
}

func toAPIExpense(row expensedb.Expense) (expenseapi.Expense, error) {
	id, err := fromPgUUID(row.ID)
	if err != nil {
		return expenseapi.Expense{}, err
	}
	if !row.SpentAt.Valid || !row.CreatedAt.Valid || !row.UpdatedAt.Valid {
		return expenseapi.Expense{}, errors.New("expense row has invalid timestamps")
	}

	return expenseapi.Expense{
		Id:        openapi_types.UUID(id),
		Title:     row.Title,
		Amount:    row.Amount,
		Category:  row.Category,
		SpentAt:   row.SpentAt.Time,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

func validateCreate(title string, amount float64, category string) error {
	if strings.TrimSpace(title) == "" {
		return errors.New("title is required")
	}
	if strings.TrimSpace(category) == "" {
		return errors.New("category is required")
	}
	if amount < 0 {
		return errors.New("amount must be >= 0")
	}
	return nil
}

func toPgUUID(id uuid.UUID) pgtype.UUID {
	var out pgtype.UUID
	copy(out.Bytes[:], id[:])
	out.Valid = true
	return out
}

func fromPgUUID(id pgtype.UUID) (uuid.UUID, error) {
	if !id.Valid {
		return uuid.Nil, errors.New("invalid uuid")
	}
	return uuid.FromBytes(id.Bytes[:])
}

func toPgTime(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{
		Time:  t.UTC(),
		Valid: true,
	}
}

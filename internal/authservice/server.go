package authservice

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"expense_tracker/internal/gen/authapi"
	"expense_tracker/internal/gen/authdb"
	"expense_tracker/internal/platform/jwtx"
	"expense_tracker/internal/platform/middleware"
	"expense_tracker/internal/platform/password"
)

type Server struct {
	db      authdb.Querier
	tokens  *jwtx.Manager
	logger  *slog.Logger
	metrics Metrics
}

func NewServer(db authdb.Querier, tokens *jwtx.Manager, logger *slog.Logger) *Server {
	return &Server{
		db:      db,
		tokens:  tokens,
		logger:  logger,
		metrics: noopMetrics{},
	}
}

func (s *Server) SetMetrics(metrics Metrics) {
	if metrics != nil {
		s.metrics = metrics
	}
}

func (s *Server) RegisterUser(ctx context.Context, request authapi.RegisterUserRequestObject) (authapi.RegisterUserResponseObject, error) {
	if request.Body == nil {
		s.metrics.ObserveRegistration("invalid_request")
		return authapi.RegisterUser400JSONResponse{Error: "request body is required"}, nil
	}

	email := normalizeEmail(string(request.Body.Email))
	if err := validateCredentials(email, request.Body.Password); err != nil {
		s.metrics.ObserveRegistration("invalid_request")
		return authapi.RegisterUser400JSONResponse{Error: err.Error()}, nil
	}

	passwordHash, err := password.Hash(request.Body.Password)
	if err != nil {
		s.metrics.ObserveRegistration("internal_error")
		return nil, err
	}

	user, err := s.db.CreateUser(ctx, authdb.CreateUserParams{
		Email:        email,
		PasswordHash: passwordHash,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			s.metrics.ObserveRegistration("duplicate_email")
			return authapi.RegisterUser409JSONResponse{Error: "email already exists"}, nil
		}
		s.metrics.ObserveRegistration("internal_error")
		return nil, err
	}

	authPayload, err := s.authResponse(user)
	if err != nil {
		s.metrics.ObserveRegistration("internal_error")
		return nil, err
	}

	s.metrics.ObserveRegistration("success")
	return authapi.RegisterUser201JSONResponse(authPayload), nil
}

func (s *Server) LoginUser(ctx context.Context, request authapi.LoginUserRequestObject) (authapi.LoginUserResponseObject, error) {
	if request.Body == nil {
		s.metrics.ObserveLogin("invalid_request")
		return authapi.LoginUser400JSONResponse{Error: "request body is required"}, nil
	}

	email := normalizeEmail(string(request.Body.Email))
	if err := validateCredentials(email, request.Body.Password); err != nil {
		s.metrics.ObserveLogin("invalid_request")
		return authapi.LoginUser400JSONResponse{Error: err.Error()}, nil
	}

	user, err := s.db.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.metrics.ObserveLogin("invalid_credentials")
			return authapi.LoginUser401JSONResponse{Error: "invalid credentials"}, nil
		}
		s.metrics.ObserveLogin("internal_error")
		return nil, err
	}

	if err := password.Check(user.PasswordHash, request.Body.Password); err != nil {
		s.metrics.ObserveLogin("invalid_credentials")
		return authapi.LoginUser401JSONResponse{Error: "invalid credentials"}, nil
	}

	authPayload, err := s.authResponse(user)
	if err != nil {
		s.metrics.ObserveLogin("internal_error")
		return nil, err
	}

	s.metrics.ObserveLogin("success")
	return authapi.LoginUser200JSONResponse(authPayload), nil
}

func (s *Server) GetCurrentUser(ctx context.Context, _ authapi.GetCurrentUserRequestObject) (authapi.GetCurrentUserResponseObject, error) {
	userID, err := middleware.UserIDFromContext(ctx)
	if err != nil {
		s.metrics.ObserveCurrentUser("unauthorized")
		return authapi.GetCurrentUser401JSONResponse{Error: "unauthorized"}, nil
	}

	user, err := s.db.GetUserByID(ctx, toPgUUID(userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.metrics.ObserveCurrentUser("unauthorized")
			return authapi.GetCurrentUser401JSONResponse{Error: "unauthorized"}, nil
		}
		s.metrics.ObserveCurrentUser("internal_error")
		return nil, err
	}

	out, err := toAPIUser(user)
	if err != nil {
		s.metrics.ObserveCurrentUser("internal_error")
		return nil, err
	}

	s.metrics.ObserveCurrentUser("success")
	return authapi.GetCurrentUser200JSONResponse(out), nil
}

func (s *Server) authResponse(user authdb.User) (authapi.AuthResponse, error) {
	outUser, err := toAPIUser(user)
	if err != nil {
		return authapi.AuthResponse{}, err
	}

	id := uuid.UUID(outUser.Id)
	token, err := s.tokens.Generate(id, string(outUser.Email))
	if err != nil {
		return authapi.AuthResponse{}, err
	}

	return authapi.AuthResponse{
		Token: token,
		User:  outUser,
	}, nil
}

func toAPIUser(user authdb.User) (authapi.User, error) {
	if !user.CreatedAt.Valid {
		return authapi.User{}, errors.New("user has invalid created_at")
	}

	id, err := fromPgUUID(user.ID)
	if err != nil {
		return authapi.User{}, err
	}

	return authapi.User{
		Id:        openapi_types.UUID(id),
		Email:     openapi_types.Email(user.Email),
		CreatedAt: user.CreatedAt.Time,
	}, nil
}

func validateCredentials(email, rawPassword string) error {
	if _, err := mail.ParseAddress(email); err != nil {
		return errors.New("invalid email")
	}
	if len(rawPassword) < 6 {
		return errors.New("password must be at least 6 characters")
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func toPgUUID(id uuid.UUID) pgtype.UUID {
	var out pgtype.UUID
	copy(out.Bytes[:], id[:])
	out.Valid = true
	return out
}

func fromPgUUID(id pgtype.UUID) (uuid.UUID, error) {
	if !id.Valid {
		return uuid.Nil, errors.New("invalid uuid value")
	}
	return uuid.FromBytes(id.Bytes[:])
}

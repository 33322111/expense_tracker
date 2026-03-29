package expense_tracker

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen -config oapi.auth.yaml api/auth.yaml
//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen -config oapi.expense.yaml api/expense.yaml
//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc generate -f sqlc.auth.yaml
//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc generate -f sqlc.expense.yaml

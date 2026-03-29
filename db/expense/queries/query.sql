-- name: CreateExpense :one
INSERT INTO expenses (user_id, title, amount, category, spent_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, title, amount, category, spent_at, created_at, updated_at;

-- name: ListExpensesByUser :many
SELECT id, user_id, title, amount, category, spent_at, created_at, updated_at
FROM expenses
WHERE user_id = $1
ORDER BY spent_at DESC, created_at DESC;

-- name: GetExpenseByIDAndUser :one
SELECT id, user_id, title, amount, category, spent_at, created_at, updated_at
FROM expenses
WHERE id = $1 AND user_id = $2;

-- name: UpdateExpense :one
UPDATE expenses
SET title = $3,
    amount = $4,
    category = $5,
    spent_at = $6,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, title, amount, category, spent_at, created_at, updated_at;

-- name: DeleteExpense :execrows
DELETE FROM expenses
WHERE id = $1 AND user_id = $2;

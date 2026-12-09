-- +goose Up
CREATE TABLE budgets (
    user_id BIGINT NOT NULL,
    category TEXT NOT NULL,
    limit_amount NUMERIC(14, 2) NOT NULL CHECK (limit_amount > 0),
    PRIMARY KEY (user_id, category)
);

CREATE TABLE transactions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    category TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    date DATE NOT NULL
);

CREATE INDEX transactions_user_category_date_idx ON transactions (user_id, category, date);
CREATE INDEX transactions_user_date_idx ON transactions (user_id, date);

-- +goose Down
DROP INDEX IF EXISTS transactions_user_date_idx;
DROP INDEX IF EXISTS transactions_user_category_date_idx;
DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS budgets;

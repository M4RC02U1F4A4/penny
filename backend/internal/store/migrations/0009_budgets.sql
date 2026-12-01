-- Category budgets (issue #135): the definition and the history of its
-- amount. Spent, carry-over and pace are computed from the transactions on
-- every request, never stored.
CREATE TABLE budgets (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id TEXT NOT NULL,
    period      TEXT NOT NULL CHECK (period IN ('month', 'quarter', 'year', 'custom')),
    start       TEXT NOT NULL,
    end_date    TEXT,
    carry       INTEGER NOT NULL DEFAULT 0,
    archived_on TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (id, user_id),
    FOREIGN KEY (category_id, user_id) REFERENCES categories (id, user_id)
);
CREATE INDEX budgets_user ON budgets (user_id, category_id);

CREATE TABLE budget_amounts (
    budget_id   TEXT NOT NULL REFERENCES budgets (id) ON DELETE CASCADE,
    from_date   TEXT NOT NULL,
    amount      INTEGER NOT NULL CHECK (amount >= 0),
    reset_carry INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (budget_id, from_date)
);

-- A budget's pace tells a transaction posted by a series from the others.
CREATE INDEX occurrences_transaction ON occurrences (transaction_id);

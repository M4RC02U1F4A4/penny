-- penny:foreign-keys-off
-- Drafts (issue #166): a transaction saved with only a date and an amount,
-- which counts in nothing until it is completed. A draft may have no
-- account yet, so account_id becomes nullable; only an income or an
-- expense can be a draft. SQLite cannot drop NOT NULL in place: the table
-- is rebuilt like in 0013.

CREATE TABLE transactions_new (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id          TEXT,
    date                TEXT NOT NULL,
    amount              INTEGER NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    category_id         TEXT,
    merchant_id         TEXT,
    note                TEXT NOT NULL DEFAULT '',
    needs_review        INTEGER NOT NULL DEFAULT 0,
    external_id         TEXT,
    transfer_id         TEXT,
    leg                 TEXT CHECK (leg IN ('out', 'in', 'fee')),
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    capital_flow        INTEGER NOT NULL DEFAULT 0,
    fee_cost_account_id TEXT,
    cashback_bp         INTEGER,
    cashback_account_id TEXT,
    cashback_of         TEXT,
    event_id            TEXT,
    split_id            TEXT,
    split_position      INTEGER,
    draft               INTEGER NOT NULL DEFAULT 0,
    CHECK (account_id IS NOT NULL OR draft = 1),
    CHECK (draft = 0 OR (transfer_id IS NULL AND split_id IS NULL AND cashback_of IS NULL AND cashback_bp IS NULL)),
    UNIQUE (id, user_id),
    UNIQUE (user_id, external_id),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (category_id, user_id) REFERENCES categories (id, user_id),
    FOREIGN KEY (merchant_id, user_id) REFERENCES merchants (id, user_id),
    FOREIGN KEY (transfer_id, user_id) REFERENCES transfers (id, user_id),
    FOREIGN KEY (fee_cost_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (cashback_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (cashback_of, user_id) REFERENCES transactions (id, user_id),
    FOREIGN KEY (event_id, user_id) REFERENCES events (id, user_id),
    FOREIGN KEY (split_id, user_id) REFERENCES splits (id, user_id)
);
INSERT INTO transactions_new (id, user_id, account_id, date, amount, description, category_id, merchant_id, note, needs_review,
    external_id, transfer_id, leg, created_at, updated_at, capital_flow, fee_cost_account_id, cashback_bp, cashback_account_id,
    cashback_of, event_id, split_id, split_position)
SELECT id, user_id, account_id, date, amount, description, category_id, merchant_id, note, needs_review,
    external_id, transfer_id, leg, created_at, updated_at, capital_flow, fee_cost_account_id, cashback_bp, cashback_account_id,
    cashback_of, event_id, split_id, split_position FROM transactions;
DROP TABLE transactions;
ALTER TABLE transactions_new RENAME TO transactions;
CREATE INDEX transactions_user_date ON transactions (user_id, date DESC, id DESC);
CREATE INDEX transactions_account_date ON transactions (user_id, account_id, date);
CREATE INDEX transactions_transfer ON transactions (transfer_id);
CREATE INDEX transactions_category ON transactions (user_id, category_id);
CREATE INDEX transactions_merchant ON transactions (user_id, merchant_id);
CREATE INDEX transactions_cashback_of ON transactions (cashback_of);
CREATE INDEX transactions_event ON transactions (event_id);
CREATE INDEX transactions_split ON transactions (split_id);

-- penny:foreign-keys-off
-- The columns added to transactions after the first schema, and the event
-- of a split, referenced their parent by id alone. They now reference
-- (id, user_id), like the first ones, so the schema itself refuses a row
-- pointing at another user's (issue #150). SQLite cannot change a foreign
-- key in place: the tables are rebuilt with foreign keys off, and the
-- migration checks them all before it commits.

CREATE TABLE splits_new (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id  TEXT NOT NULL,
    date        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    merchant_id TEXT,
    note        TEXT NOT NULL DEFAULT '',
    event_id    TEXT,
    external_id TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (id, user_id),
    UNIQUE (user_id, external_id),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (merchant_id, user_id) REFERENCES merchants (id, user_id),
    FOREIGN KEY (event_id, user_id) REFERENCES events (id, user_id)
);
INSERT INTO splits_new (id, user_id, account_id, date, description, merchant_id, note, event_id, external_id, created_at, updated_at)
SELECT id, user_id, account_id, date, description, merchant_id, note, event_id, external_id, created_at, updated_at FROM splits;
DROP TABLE splits;
ALTER TABLE splits_new RENAME TO splits;
CREATE INDEX splits_user ON splits (user_id, date);

CREATE TABLE transactions_new (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id          TEXT NOT NULL,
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

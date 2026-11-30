-- The first schema of Penny.
--
-- Every row but users and settings belongs to one user. Data rows carry
-- UNIQUE (id, user_id) and reference each other through (x_id, user_id), so
-- the database itself refuses a reference to another user's row. Deleting a
-- user deletes everything it owns; between data rows nothing cascades: the
-- store moves or refuses explicitly.
--
-- Money is INTEGER cents, dates are TEXT YYYY-MM-DD, instants are TEXT
-- RFC 3339 in UTC, booleans are INTEGER 0/1.

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL,
    username_key  TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL DEFAULT '',
    email         TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    disabled      INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL,
    last_login_at TEXT
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE api_tokens (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    scope        TEXT NOT NULL CHECK (scope IN ('read', 'read-write')),
    token_hash   TEXT NOT NULL UNIQUE,
    hint         TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    last_used_at TEXT
);
CREATE INDEX api_tokens_user ON api_tokens (user_id);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE accounts (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('cash', 'investment')),
    subtype         TEXT NOT NULL,
    color           TEXT NOT NULL,
    icon            TEXT NOT NULL,
    opening_date    TEXT NOT NULL,
    opening_balance INTEGER NOT NULL DEFAULT 0,
    archived        INTEGER NOT NULL DEFAULT 0,
    sort_order      INTEGER NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL,
    UNIQUE (id, user_id),
    UNIQUE (user_id, name)
);

CREATE TABLE valuations (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id TEXT NOT NULL,
    date       TEXT NOT NULL,
    value      INTEGER NOT NULL,
    UNIQUE (id, user_id),
    UNIQUE (account_id, date),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id)
);

CREATE TABLE categories (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    name_key   TEXT NOT NULL,
    color      TEXT NOT NULL,
    icon       TEXT NOT NULL,
    parent_id  TEXT,
    system_key TEXT,
    sort_order INTEGER NOT NULL DEFAULT 0,
    UNIQUE (id, user_id),
    UNIQUE (user_id, name_key),
    UNIQUE (user_id, system_key),
    FOREIGN KEY (parent_id, user_id) REFERENCES categories (id, user_id)
);

CREATE TABLE merchants (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    name_key   TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (id, user_id),
    UNIQUE (user_id, name_key)
);

CREATE TABLE transfers (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    from_account_id     TEXT NOT NULL,
    to_account_id       TEXT NOT NULL,
    date                TEXT NOT NULL,
    amount              INTEGER NOT NULL CHECK (amount > 0),
    fee                 INTEGER NOT NULL DEFAULT 0 CHECK (fee >= 0),
    fee_account_id      TEXT,
    fee_cost_account_id TEXT,
    fee_category_id     TEXT,
    note                TEXT NOT NULL DEFAULT '',
    external_id         TEXT,
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    UNIQUE (id, user_id),
    UNIQUE (user_id, external_id),
    FOREIGN KEY (from_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (to_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (fee_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (fee_cost_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (fee_category_id, user_id) REFERENCES categories (id, user_id)
);
CREATE INDEX transfers_user_date ON transfers (user_id, date);

CREATE TABLE transactions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id   TEXT NOT NULL,
    date         TEXT NOT NULL,
    amount       INTEGER NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    category_id  TEXT,
    merchant_id  TEXT,
    note         TEXT NOT NULL DEFAULT '',
    needs_review INTEGER NOT NULL DEFAULT 0,
    external_id  TEXT,
    transfer_id  TEXT,
    leg          TEXT CHECK (leg IN ('out', 'in', 'fee')),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    UNIQUE (id, user_id),
    UNIQUE (user_id, external_id),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (category_id, user_id) REFERENCES categories (id, user_id),
    FOREIGN KEY (merchant_id, user_id) REFERENCES merchants (id, user_id),
    FOREIGN KEY (transfer_id, user_id) REFERENCES transfers (id, user_id)
);
CREATE INDEX transactions_user_date ON transactions (user_id, date DESC, id DESC);
CREATE INDEX transactions_account_date ON transactions (user_id, account_id, date);
CREATE INDEX transactions_transfer ON transactions (transfer_id);
CREATE INDEX transactions_category ON transactions (user_id, category_id);
CREATE INDEX transactions_merchant ON transactions (user_id, merchant_id);

CREATE TABLE series (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind                TEXT NOT NULL CHECK (kind IN ('transaction', 'transfer')),
    account_id          TEXT NOT NULL,
    to_account_id       TEXT,
    amount              INTEGER NOT NULL,
    fee                 INTEGER NOT NULL DEFAULT 0,
    fee_account_id      TEXT,
    fee_cost_account_id TEXT,
    description         TEXT NOT NULL DEFAULT '',
    category_id         TEXT,
    merchant_id         TEXT,
    note                TEXT NOT NULL DEFAULT '',
    every_n             INTEGER NOT NULL CHECK (every_n >= 1),
    unit                TEXT NOT NULL CHECK (unit IN ('day', 'week', 'month', 'year')),
    anchor_date         TEXT NOT NULL,
    start_date          TEXT NOT NULL,
    end_date            TEXT,
    active              INTEGER NOT NULL DEFAULT 1,
    auto_post           INTEGER NOT NULL DEFAULT 1,
    created_on          TEXT NOT NULL,
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    UNIQUE (id, user_id),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (to_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (fee_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (fee_cost_account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (category_id, user_id) REFERENCES categories (id, user_id),
    FOREIGN KEY (merchant_id, user_id) REFERENCES merchants (id, user_id)
);

CREATE TABLE occurrences (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    series_id      TEXT NOT NULL,
    due_date       TEXT NOT NULL,
    state          TEXT NOT NULL CHECK (state IN ('pending', 'posted', 'skipped')),
    transaction_id TEXT,
    transfer_id    TEXT,
    UNIQUE (id, user_id),
    UNIQUE (series_id, due_date),
    FOREIGN KEY (series_id, user_id) REFERENCES series (id, user_id),
    FOREIGN KEY (transaction_id, user_id) REFERENCES transactions (id, user_id),
    FOREIGN KEY (transfer_id, user_id) REFERENCES transfers (id, user_id)
);
CREATE INDEX occurrences_user_state ON occurrences (user_id, state);

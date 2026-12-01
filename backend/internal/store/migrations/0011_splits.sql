-- One payment split into several expenses (issue #140): the split holds
-- what the payment shares, its parts are ordinary transactions with
-- split_id, each in its own category, edited only through the split.
CREATE TABLE splits (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id  TEXT NOT NULL,
    date        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    merchant_id TEXT,
    note        TEXT NOT NULL DEFAULT '',
    event_id    TEXT REFERENCES events (id),
    external_id TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (id, user_id),
    UNIQUE (user_id, external_id),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id),
    FOREIGN KEY (merchant_id, user_id) REFERENCES merchants (id, user_id)
);
CREATE INDEX splits_user ON splits (user_id, date);

ALTER TABLE transactions ADD COLUMN split_id TEXT REFERENCES splits (id);
ALTER TABLE transactions ADD COLUMN split_position INTEGER;
CREATE INDEX transactions_split ON transactions (split_id);

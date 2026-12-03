-- Money others owe back for an expense (issue #200): each share is a person
-- and an amount, positive, on an expense that counts in full. A share comes
-- back as a refund, an income in the expense's category, linked by
-- refund_id; or it is let go (forgiven_on) and stays at the user's charge.
-- It is open while it has neither.
CREATE TABLE owed_shares (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expense_id  TEXT NOT NULL,
    person      TEXT NOT NULL,
    amount      INTEGER NOT NULL CHECK (amount > 0),
    position    INTEGER NOT NULL,
    refund_id   TEXT,
    forgiven_on TEXT,
    created_at  TEXT NOT NULL,
    CHECK (refund_id IS NULL OR forgiven_on IS NULL),
    UNIQUE (id, user_id),
    FOREIGN KEY (expense_id, user_id) REFERENCES transactions (id, user_id),
    FOREIGN KEY (refund_id, user_id) REFERENCES transactions (id, user_id)
);
CREATE INDEX owed_shares_expense ON owed_shares (expense_id, position);
CREATE INDEX owed_shares_refund ON owed_shares (refund_id);
CREATE INDEX owed_shares_open ON owed_shares (user_id, refund_id, forgiven_on);

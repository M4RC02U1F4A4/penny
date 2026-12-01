-- Event budgets (issue #136): a total for expenses of any category, added
-- to the event by hand. A transaction is in at most one event.
CREATE TABLE events (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    amount      INTEGER NOT NULL CHECK (amount >= 0),
    start       TEXT,
    end_date    TEXT,
    icon        TEXT NOT NULL,
    color       TEXT NOT NULL,
    archived_on TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (id, user_id)
);
CREATE INDEX events_user ON events (user_id);

ALTER TABLE transactions ADD COLUMN event_id TEXT REFERENCES events (id);
CREATE INDEX transactions_event ON transactions (event_id);

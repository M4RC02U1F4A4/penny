-- Push notifications (issue #156): the server's VAPID key, the devices
-- that receive them, what each user wants, and what was already sent, so
-- that every notification goes out once.
CREATE TABLE push_keys (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    private_key TEXT NOT NULL,
    created_at  TEXT NOT NULL
);

CREATE TABLE push_subscriptions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint   TEXT NOT NULL UNIQUE,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    label      TEXT NOT NULL DEFAULT '',
    language   TEXT,
    origin     TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (id, user_id)
);
CREATE INDEX push_subscriptions_user ON push_subscriptions (user_id);

CREATE TABLE push_sent (
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind    TEXT NOT NULL,
    ref     TEXT NOT NULL,
    sent_on TEXT NOT NULL,
    PRIMARY KEY (user_id, kind, ref)
);

ALTER TABLE users ADD COLUMN notify_due INTEGER NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN notify_over INTEGER NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN notify_pace INTEGER NOT NULL DEFAULT 0;

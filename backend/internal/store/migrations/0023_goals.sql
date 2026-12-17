-- Savings goals (issue #237). A goal follows the balance of some accounts
-- (kind accounts, from a day when since is set) or is a pot inside one
-- cash account (kind pot), filled and emptied by hand with moves that are
-- not transactions. Saved, pace and status are computed, never stored.
CREATE TABLE goals (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    target      INTEGER NOT NULL CHECK (target > 0),
    due         TEXT,
    icon        TEXT NOT NULL,
    color       TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('accounts', 'pot')),
    account_id  TEXT,
    since       TEXT,
    archived_on TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (id, user_id),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id),
    CHECK ((kind = 'pot') = (account_id IS NOT NULL)),
    CHECK (kind = 'accounts' OR since IS NULL)
);
CREATE INDEX goals_user ON goals (user_id);

-- The accounts a goal of kind accounts follows.
CREATE TABLE goal_accounts (
    goal_id    TEXT NOT NULL,
    account_id TEXT NOT NULL,
    user_id    TEXT NOT NULL,
    PRIMARY KEY (goal_id, account_id),
    FOREIGN KEY (goal_id, user_id) REFERENCES goals (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id)
);
CREATE INDEX goal_accounts_account ON goal_accounts (account_id);

-- Money put in (positive) or taken out of (negative) a pot.
CREATE TABLE goal_moves (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    goal_id    TEXT NOT NULL,
    date       TEXT NOT NULL,
    amount     INTEGER NOT NULL CHECK (amount <> 0),
    created_at TEXT NOT NULL,
    FOREIGN KEY (goal_id, user_id) REFERENCES goals (id, user_id) ON DELETE CASCADE
);
CREATE INDEX goal_moves_goal ON goal_moves (goal_id, date);

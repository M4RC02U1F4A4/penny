-- A user's own profile picture (issue #183): one per user, a square image
-- of a few kilobytes cropped by the browser, gone with the user.
CREATE TABLE avatars (
    user_id      TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    content_type TEXT NOT NULL,
    data         BLOB NOT NULL,
    updated_at   TEXT NOT NULL
);

-- A one-time code an administrator gives a user to choose a new password
-- (issue #101): only its SHA-256 is kept, with the moment it expires.
ALTER TABLE users ADD COLUMN reset_code_hash TEXT;
ALTER TABLE users ADD COLUMN reset_code_expires TEXT;

-- One-time reset codes are gone (issue #207): an administrator deletes a
-- user instead. Their two columns go with them.
ALTER TABLE users DROP COLUMN reset_code_hash;
ALTER TABLE users DROP COLUMN reset_code_expires;

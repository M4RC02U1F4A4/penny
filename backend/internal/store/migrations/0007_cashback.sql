-- Cashback from an expense (issue #110): the expense keeps the percentage
-- (basis points) and the account it goes to; the server keeps one linked
-- transaction for it, pointing back with cashback_of.
ALTER TABLE transactions ADD COLUMN cashback_bp INTEGER;
ALTER TABLE transactions ADD COLUMN cashback_account_id TEXT REFERENCES accounts (id);
ALTER TABLE transactions ADD COLUMN cashback_of TEXT REFERENCES transactions (id);
CREATE INDEX transactions_cashback_of ON transactions (cashback_of);

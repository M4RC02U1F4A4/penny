-- A transaction of a cash account can be the management cost of an
-- investment (issue #107), like the fee of a transfer with it.
ALTER TABLE transactions ADD COLUMN fee_cost_account_id TEXT REFERENCES accounts (id);

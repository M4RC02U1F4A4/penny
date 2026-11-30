-- Money paid into or taken out of an investment account from outside Penny
-- (issue #106): capital, like a transfer leg, not part of the gain.
ALTER TABLE transactions ADD COLUMN capital_flow INTEGER NOT NULL DEFAULT 0;

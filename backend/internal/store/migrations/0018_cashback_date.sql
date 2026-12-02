-- The day a cashback comes in, when it is not the expense's own (issue
-- #186): kept on the expense, null for the expense's date.
ALTER TABLE transactions ADD COLUMN cashback_date TEXT;

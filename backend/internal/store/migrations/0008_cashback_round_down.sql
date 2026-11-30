-- The cashback kept for an expense is rounded down to the cent, as banks
-- credit it (issue #116): the ones stored rounded half up are computed
-- again, and one that comes to nothing goes.
DELETE FROM transactions WHERE cashback_of IS NOT NULL
	AND (SELECT (-e.amount * e.cashback_bp) / 10000 FROM transactions e WHERE e.id = transactions.cashback_of) <= 0;
UPDATE transactions SET amount = (SELECT (-e.amount * e.cashback_bp) / 10000 FROM transactions e WHERE e.id = transactions.cashback_of)
	WHERE cashback_of IS NOT NULL;

-- A month, quarter or year budget has no end (issue #151). An import could
-- store one, and the budget then refused every change; it goes.
UPDATE budgets SET end_date = NULL WHERE period <> 'custom';

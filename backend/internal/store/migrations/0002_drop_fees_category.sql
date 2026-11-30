-- "Commissioni" is no longer a system category (issue #15). An unused one
-- is deleted; a used one becomes an ordinary category, so what it holds
-- stays where it is. Investimenti is created by the store when it opens.
DELETE FROM categories
WHERE system_key = 'fees'
  AND NOT EXISTS (SELECT 1 FROM transactions t WHERE t.category_id = categories.id)
  AND NOT EXISTS (SELECT 1 FROM transfers x WHERE x.fee_category_id = categories.id)
  AND NOT EXISTS (SELECT 1 FROM series s WHERE s.category_id = categories.id);

UPDATE categories SET system_key = NULL WHERE system_key = 'fees';

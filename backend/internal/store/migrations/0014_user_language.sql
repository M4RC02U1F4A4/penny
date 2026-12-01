-- The language of the interface a user chose (issue #154): it, en, fr, es
-- or de. Null leaves it to the browser.
ALTER TABLE users ADD COLUMN language TEXT;

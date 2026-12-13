-- The reports tell every leg of a transfer posted by a series from the
-- others, as the list does (issue #224).
CREATE INDEX occurrences_transfer ON occurrences (transfer_id);

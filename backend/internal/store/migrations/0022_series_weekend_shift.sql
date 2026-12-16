-- What a series does with a due date on a Saturday or a Sunday (issue #231):
-- none posts it on that day, previous_friday on the Friday before,
-- next_monday on the Monday after. Existing series keep posting on the day.
ALTER TABLE series ADD COLUMN weekend_shift TEXT NOT NULL DEFAULT 'none'
    CHECK (weekend_shift IN ('none', 'previous_friday', 'next_monday'));

-- The day a series was last resumed or rescheduled (issue #22): due dates
-- before it are posted only by hand, like those before created_on.
ALTER TABLE series ADD COLUMN posts_from TEXT;

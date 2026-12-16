-- Goal achievement is now derived from log history instead of being written
-- by a GET. See docs/02-data-model.md, "Goals".

-- The user's local day the goal was set: achievement counts only streaks
-- reached on or after it. Existing goals use their UTC creation date.
ALTER TABLE goals ADD COLUMN created_on DATE;
UPDATE goals SET created_on = created_at::date;
ALTER TABLE goals ALTER COLUMN created_on SET NOT NULL;

-- `status` now records only the user's intent. Every goal previously stored
-- as achieved reached its target after it was set, so the history still
-- derives it as achieved.
UPDATE goals SET status = 'active' WHERE status = 'achieved';
ALTER TABLE goals ADD CONSTRAINT ck_goals_status_is_intent CHECK (status IN ('active', 'abandoned'));

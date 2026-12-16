-- Flexible schedules for build habits: every day, chosen weekdays, or N days
-- per week. Scoring rules: docs/02-data-model.md, "Schedules".

CREATE TYPE schedule_kind AS ENUM ('daily', 'weekdays', 'weekly');

ALTER TABLE habits
    ADD COLUMN schedule_kind     schedule_kind NOT NULL DEFAULT 'daily',
    -- Bitmask of weekdays, bit 0 = Monday. Meaningful for 'weekdays' only.
    ADD COLUMN schedule_days     SMALLINT NOT NULL DEFAULT 127,
    -- Target days per Monday–Sunday week. Meaningful for 'weekly' only.
    ADD COLUMN schedule_per_week SMALLINT;

ALTER TABLE habits
    ADD CONSTRAINT ck_habits_schedule_shape CHECK (
        (schedule_kind = 'daily')
        OR (schedule_kind = 'weekdays' AND schedule_days BETWEEN 1 AND 127)
        OR (schedule_kind = 'weekly' AND schedule_per_week BETWEEN 1 AND 6)
    ),
    -- "Stop smoking three times a week" is not a thing: breaking is daily.
    ADD CONSTRAINT ck_habits_break_is_daily CHECK (type = 'build' OR schedule_kind = 'daily');

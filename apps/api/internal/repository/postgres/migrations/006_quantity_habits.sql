-- Measurable build habits ("2000 ml", "20 pages"). See docs/02-data-model.md,
-- "Amounts".
--
-- A day below target is logged with the new status 'partial'. Every existing
-- rule — streaks, schedules, goals, insights — counts only 'completed', so
-- partial progress is kept and shown without counting as a done day.
ALTER TYPE log_status ADD VALUE IF NOT EXISTS 'partial';

ALTER TABLE habits
    ADD COLUMN target_amount INTEGER,
    ADD COLUMN target_unit   VARCHAR(16),
    ADD CONSTRAINT ck_habits_target_shape CHECK (
        (target_amount IS NULL AND target_unit IS NULL)
        OR (target_amount BETWEEN 1 AND 100000 AND target_unit IS NOT NULL AND length(target_unit) > 0)
    ),
    -- A break habit has nothing to measure: any occurrence is a relapse.
    ADD CONSTRAINT ck_habits_break_no_target CHECK (type = 'build' OR target_amount IS NULL);

-- The day's total for a measurable habit; NULL for plain check-ins.
ALTER TABLE habit_logs
    ADD COLUMN amount INTEGER CHECK (amount IS NULL OR amount BETWEEN 1 AND 1000000);

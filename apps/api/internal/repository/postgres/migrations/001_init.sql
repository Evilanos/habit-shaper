-- Initial schema. The reasoning behind each table is in docs/02-data-model.md.

CREATE TYPE habit_type  AS ENUM ('build', 'break');
CREATE TYPE log_status  AS ENUM ('completed', 'relapsed');
CREATE TYPE goal_status AS ENUM ('active', 'achieved', 'abandoned');

CREATE TABLE users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         VARCHAR(255) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    display_name  VARCHAR(100),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_users_email UNIQUE (email),
    CONSTRAINT ck_users_email_lower CHECK (email = lower(email))
);

CREATE TABLE habits (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        VARCHAR(120) NOT NULL,
    type        habit_type NOT NULL,
    description VARCHAR(500),
    color       CHAR(7),
    icon        VARCHAR(16),
    -- The user's local calendar day at creation. Anchors a break habit's clean
    -- streak; deriving it from created_at in UTC would land on the wrong day
    -- for anyone far enough from Greenwich.
    created_on  DATE NOT NULL,
    archived_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_habits_user_active ON habits (user_id, archived_at);

-- One row per habit per calendar day. The absence of a row is meaningful: for
-- a build habit it is a missed day, for a break habit it is a clean day.
CREATE TABLE habit_logs (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    habit_id   BIGINT NOT NULL REFERENCES habits (id) ON DELETE CASCADE,
    -- Denormalised so every read is scoped by owner without a join.
    user_id    BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    log_date   DATE NOT NULL,
    status     log_status NOT NULL,
    note       VARCHAR(300),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_logs_habit_date UNIQUE (habit_id, log_date)
);
CREATE INDEX idx_logs_user_date ON habit_logs (user_id, log_date);

-- A goal has no build/break column: it inherits its habit's nature, which
-- removes a class of inconsistency by construction.
CREATE TABLE goals (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    habit_id    BIGINT NOT NULL REFERENCES habits (id) ON DELETE CASCADE,
    title       VARCHAR(160) NOT NULL,
    description VARCHAR(500),
    target_days INTEGER CHECK (target_days IS NULL OR target_days > 0),
    target_date DATE,
    status      goal_status NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_goals_user_status ON goals (user_id, status);
CREATE INDEX idx_goals_habit ON goals (habit_id);

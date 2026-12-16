-- Daily reminders delivered by Web Push. See docs/01-architecture.md, "Reminders".

-- The server must know the user's clock to send "07:00" at 07:00 for them,
-- and their language to word the notification. Both are reported by the
-- device; the defaults are only placeholders until it does.
ALTER TABLE users
    ADD COLUMN timezone VARCHAR(64) NOT NULL DEFAULT 'UTC',
    ADD COLUMN locale   VARCHAR(8)  NOT NULL DEFAULT 'en';

-- Local wall-clock time, minute precision. NULL means no reminder.
ALTER TABLE habits ADD COLUMN reminder_time TIME(0);
CREATE INDEX idx_habits_reminder ON habits (reminder_time) WHERE reminder_time IS NOT NULL AND archived_at IS NULL;

-- One row per browser/device that agreed to receive pushes. The endpoint is
-- unique: re-subscribing the same device updates its keys and owner.
CREATE TABLE push_subscriptions (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint     TEXT NOT NULL,
    p256dh       TEXT NOT NULL,
    auth         TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_sent_at TIMESTAMPTZ,
    CONSTRAINT uq_push_endpoint UNIQUE (endpoint)
);
CREATE INDEX idx_push_user ON push_subscriptions (user_id);

-- Claims a reminder for one habit on one local day. Inserting the row is how
-- a scheduler tick takes ownership of a delivery, so a restart, a slow tick or
-- a second API replica can never send the same reminder twice.
CREATE TABLE reminder_deliveries (
    habit_id   BIGINT NOT NULL REFERENCES habits (id) ON DELETE CASCADE,
    local_date DATE NOT NULL,
    sent_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (habit_id, local_date)
);

-- Server-generated settings that must survive restarts, such as the VAPID
-- key pair: if it changed, every existing push subscription would stop working.
CREATE TABLE app_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

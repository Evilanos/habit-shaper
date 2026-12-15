# Data model & scoring rules

```
users 1──* habits 1──* habit_logs
              1
              └──* goals
```

Schema: `apps/api/internal/repository/postgres/migrations/001_init.sql`.

| Table | Key points |
|---|---|
| `users` | Email is stored lowercase (a `CHECK` enforces it) and is `UNIQUE`. Passwords are stored as bcrypt hashes. |
| `habits` | `type habit_type` is `build` or `break` and cannot change. `created_on DATE` is the user's local day. `archived_at` is a soft archive, so history is kept. |
| `habit_logs` | One row per habit per day: `UNIQUE (habit_id, log_date)`. `status` follows from the habit type and is never chosen by the client. `user_id` is denormalised so every read can be scoped without a join. |
| `goals` | Linked to one habit, with no type of its own. `target_days`, `target_date` and a status of `active`, `achieved` or `abandoned`. |

No row for a day carries meaning: for a build habit the day was **missed**,
for a break habit the day was **clean**.

## Scoring (`internal/domain/streak.go`)

`today` is always the client's local calendar day.

**Build: current streak.** Count consecutive completed days back from today.
If today is not logged yet, start counting from yesterday, so the streak stays
alive until midnight.

```
Mon Tue Wed  Thu(today, unchecked) → 3
Mon Tue ---  Thu(today, checked)   → 1
```

**Break: clean streak.** This is the number of whole days since the last
relapse, or since `created_on` if there has never been one. A habit created
today and a relapse logged today both read 0, because nothing is banked yet.

**Longest streak.** For a build habit, the longest run of adjacent completed
days. For a break habit, the longest gap between relapses: from creation to
the first relapse, between each pair of relapses (minus 1, since a relapse
day is not clean), and from the last relapse to today.

```
30-day-old break habit, relapses 20 and 2 days ago → gaps 10, 17, 2 → best 17, current 2
```

**Weekly window.** The window is `min(7, lifetime_days)`. A habit created
today has a window of 1. It cannot have missed the six days before it existed.
If `created_on` is later than the day being scored, the window falls back to
7. The fields satisfy `weeklyCompletedDays + weeklyMissedDays =
weeklyWindowDays`. For break habits "completed" means clean. The rate is
rounded to 4 decimals.

**Goals.** `progressDays` is the linked habit's current streak, computed when
the goal is read. `progressRate = min(1, progressDays / targetDays)`, or `null`
when the goal has no day target. The first time the target is met, the status
is **persisted** as `achieved`. A later relapse does not take it back. Only
the user can set a goal to `abandoned`.

**Insights.** Each day in the range counts only the habits that existed on
that day (`created_on ≤ day`). A day is "perfect" when every tracked habit was
done or clean. A habit created yesterday therefore does not lower last month's
rate.

## Validation

| Field | Rule |
|---|---|
| email | Valid address, ≤255 characters, lowercased |
| password | 8 characters to 72 bytes |
| habit.name | 1–120 characters after trimming |
| habit.type | `build` or `break`. Sending it in a PATCH returns 400 with `fields.type`. |
| color | `#rrggbb` |
| log day | Not after the client's today. Not before `created_on`. At most 365 days back. The habit must not be archived. |
| client `today` | At most one day ahead of the server's UTC date (UTC+14 is the furthest timezone) |
| goal.targetDays | 1–3650 |
| goal.targetDate | Today or later when newly set. An unchanged past deadline may be sent back as-is. |
| insights.days | 7–90 |

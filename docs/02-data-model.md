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
| `goals` | Linked to one habit, with no type of its own. Has `target_days`, `target_date`, and `created_on` (the user's local day the goal was set). `status` records intent only, `active` or `abandoned`; achieved is derived. |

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

**Schedules** (build habits only; `internal/domain/streak_schedule.go`).
Break habits are always daily, and the database enforces it.

| Schedule | Streak counts | Weekly figures | Part of today's plan |
|---|---|---|---|
| `daily` | consecutive days (rules above) | trailing 7-day window | always |
| `weekdays`, e.g. Mon–Fri | consecutive **scheduled** days | scheduled days in the trailing window | only on scheduled days |
| `weekly`, N per week | consecutive Monday–Sunday **weeks** with ≥ N days | this week: `min(done, N)` of N | until this week's N are met, or if checked today |

- **Weekdays.** A day off neither extends nor breaks the streak. Thursday,
  Friday, weekend, Monday is a 3-day streak. A log on a day off is an
  *extra*: it is kept, but it does not count and does not bridge a missed
  scheduled day. Today, when scheduled but unchecked, is unfinished rather
  than missed, as with daily habits.
- **Weekly.** The current week is unfinished until Sunday ends. If it has
  met the target it counts; if not, it does not break the earlier run. The
  week the habit was created in counts only if met. A habit started on a
  Saturday is not held to three days that week.
- **One rule everywhere.** `streakUnit` (`days` or `weeks`) tells clients how
  to word every streak, and goal targets are counted in the same unit.
  Goal achievement calls the same `ComputeStats` for each day rather than a
  second implementation, so a goal can never disagree with the dashboard.
- **Changing a schedule is allowed.** Unlike a habit's type, a log still
  means "done"; only how the days are grouped changes.
- **Reminders** follow the schedule. No reminder fires on a day off, nor once
  a weekly target is met. **Insights** count only scheduled days. Weekly
  habits are scored per week and kept out of the daily chart.

**Amounts** (build habits only). A build habit may have a daily `target`,
such as `{amount: 2000, unit: "ml"}`. Amounts are whole numbers, so the
target is written in the unit that makes it one: 2000 ml, not 2 L.

- **Status from amount.** A day's log carries the day's **total**. If the
  total reaches the target the status is `completed`; below it, the new
  status `partial`. Every other rule (streaks, schedules, goals, insights,
  reminders) counts only `completed`, so partial progress is shown but never
  counted as done. Nothing downstream had to learn about amounts.
- **Totals, not increments.** `PUT .../logs/:day {amount}` sets the total, so
  a retried request cannot double-count. The app's "+500" button computes the
  new total itself.
- **Changing the target re-scores history.** In the same transaction, every
  logged amount is compared with the new target, so 25 pages stops counting
  when the target becomes 30. A check-in logged *before* the habit was
  measurable has no amount and stays `completed`. Removing the target makes
  every logged amount a done day.
- **Reminders still fire on a partial day.** Half a target is not done.
- **Break habits cannot be measurable.** Any occurrence is a relapse, and the
  database enforces this.
- **Older clients.** An app version from before amounts existed would treat
  any logged day, `partial` included, as done in its own UI. Server-side
  figures stay correct throughout. The PWA's update prompt brings the client
  up to date.

**Goals.** Everything about a goal's progress is derived from the habit's
logs (`internal/domain/goal_progress.go`). Nothing about it is stored, and
reading goals never writes.

- `progressDays` is the linked habit's current streak.
- `progressRate = min(1, progressDays / targetDays)`. It is `null` when the
  goal has no day target, and `1` once the goal is achieved.
- `achievedOn` is the first day, on or after the goal's `created_on`, on which
  the streak *as it stood at the start of that day* met the target. "At the
  start of the day" means a slip logged on the very day a goal is set does not
  erase the clean days banked before it.
- The status shown is `abandoned` if the user abandoned the goal, otherwise
  `achieved` if `achievedOn` is set, otherwise `active`.

An achieved goal stays achieved after a later **slip**. A slip ends the
current streak but cannot change the days before it. It does *not* stay
achieved when the record is **corrected**, that is, when the logged day that
reached the target is removed. That achievement never really happened.

Why derive instead of storing: a break-habit goal ("21 clean days") is reached
by time passing, so no write request exists to hang a status update on. The
previous design wrote `achieved` during `GET /goals`, which made reads have
side effects.

The `status` column stores only the user's intent, `active` or `abandoned`,
and a `CHECK` constraint enforces it. A client cannot `PATCH` a goal to
`achieved`.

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

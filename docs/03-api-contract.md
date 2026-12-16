# API contract

This is the contract between `apps/api` and `apps/web`. The Go side is
`internal/transport/httpapi/dto.go`. The TypeScript side is
`apps/web/src/api/types.ts`. When the contract changes, update both files and
this document together.

## Conventions

- The base path is `/api`, on the same origin as the SPA. All bodies are JSON.
- Dates use `YYYY-MM-DD` and always mean the user's **local** calendar day.
  Timestamps are ISO-8601 UTC.
- Every endpoint that computes stats or progress accepts `?date=<client today>`.
  Without it, the server falls back to its own UTC date.
- Auth uses `Authorization: Bearer <jwt>`. It is required everywhere except
  `/api/health`, `/api/auth/register` and `/api/auth/login`.
- Errors have this shape:
  `{ "error": { "code": "VALIDATION_ERROR", "message": "…", "fields": { "name": "…" } } }`
- Error codes:

  | Code | Status |
  |---|---|
  | `VALIDATION_ERROR` | 400 |
  | `UNAUTHORIZED` | 401 |
  | `NOT_FOUND` | 404 |
  | `METHOD_NOT_ALLOWED` | 405 |
  | `CONFLICT` | 409 |
  | `RATE_LIMITED` | 429, with a `Retry-After` header |
  | `INTERNAL_ERROR` | 500 |

## Endpoints

| Method | Path | Body | Success |
|---|---|---|---|
| GET | `/api/health` | — | `200 {status}`, or `503` if the database is unreachable |
| POST | `/api/auth/register` | `{email, password, displayName?}` | `201 AuthResponse` |
| POST | `/api/auth/login` | `{email, password}` | `200 AuthResponse` |
| GET | `/api/auth/me` | — | `200 PublicUser` |
| PATCH | `/api/me` | `{displayName}` | `200 PublicUser` |
| PUT | `/api/me/password` | `{currentPassword, newPassword}` | `200 AuthResponse`. Revokes every other session; this device gets the fresh token. |
| POST | `/api/me/sessions/revoke` | — | `200 AuthResponse`. Signs out every other device. |
| PUT | `/api/me/device` | `{timezone, locale}` | `200 PublicUser`. `timezone` must be an IANA zone; `locale` must be `id` or `en`. |
| GET | `/api/push/public-key` | — | `200 {publicKey}`, the VAPID application server key |
| POST | `/api/push/subscriptions` | `PushSubscription.toJSON()` | `204`. Upserts by endpoint; only `https:` endpoints are accepted. |
| DELETE | `/api/push/subscriptions` | `{endpoint}` | `204` |
| POST | `/api/push/test` | — | `200 {delivered}`, or `409` if the user has no subscribed device |
| DELETE | `/api/me` | `{password}` | `204`. Cascades to every habit, log and goal. |
| GET | `/api/habits?date&includeArchived` | — | `200 {habits: Habit[]}` |
| POST | `/api/habits?date` | `{name, type, description?, color?, icon?, reminderTime?, schedule?, target?}` | `201 Habit` |
| GET | `/api/habits/:id?date` | — | `200 Habit` |
| PATCH | `/api/habits/:id?date` | `{name?, description?, color?, icon?, archived?, reminderTime?, schedule?, target?}` | `200 Habit`. `reminderTime` is `"HH:MM"` or `null`. |
| DELETE | `/api/habits/:id` | — | `204`. Cascades to logs and goals. |
| GET | `/api/habits/:id/logs?from&to` | — | `200 {logs: HabitLog[]}`. Range is at most 400 days. |
| PUT | `/api/habits/:id/logs/:day?date` | `{note?, amount?}` | `200 {log, stats}`. Idempotent. `amount` is the day's **total**: it is required for a measurable habit and refused for a plain one. |
| DELETE | `/api/habits/:id/logs/:day?date` | — | `200 {stats}`. Unmarking a day that was never marked is not an error. |
| GET | `/api/goals?date&status` | — | `200 {goals: Goal[]}` |
| POST | `/api/goals?date` | `{habitId, title, description?, targetDays?, targetDate?}` | `201 Goal` |
| PATCH | `/api/goals/:id?date` | `{title?, description?, targetDays?, targetDate?, status?}` | `200 Goal` |
| DELETE | `/api/goals/:id` | — | `204` |
| GET | `/api/insights?date&days=7..90` | — | `200 Insights` |

On the log routes, `:day` is the day being marked and `?date` is the user's
today, which the returned `stats` are computed against. Backfilling last
Tuesday therefore still returns today's streak.

**Schedules.** `schedule` is `{kind: "daily"}`, `{kind: "weekdays", days: [0..6]}` (Monday = 0), or `{kind: "weekly", perWeek: 1..6}`. It is allowed only on build habits; on a break habit it returns 400 with `fields.schedule`. Seven weekdays are stored as daily. A `Habit`'s `stats` carry `streakUnit` (`days` or `weeks`) and `scheduledToday`. A `Goal` carries `streakUnit` too, and its `targetDays` and `progressDays` are counted in it. Per-habit insights carry `unit`.

**Amounts.** `target` is `{amount: 1..100000, unit}` or `null`, and is allowed on build habits only. A `HabitLog` carries `amount`, and its `status` may be `partial` (below target), which never counts as a done day. Changing `target` re-derives the status of every logged day. See `docs/02-data-model.md`, "Amounts".

**Goals.** A `Goal` carries the derived fields `progressDays`, `progressRate`
and `achievedOn`, plus `createdOn`. `GET /api/goals?status=achieved` filters
on the derived status. In a `PATCH`, `status` accepts only `active` or
`abandoned`; sending `achieved` returns 400 with `fields.status`.

**PATCH semantics.** A field that is absent is left unchanged. A field sent as
`null` clears the value.

**Ownership.** A habit or goal that belongs to another user returns **404**,
never 403. That includes `habitId` on goal creation, which also sets
`fields.habitId`.

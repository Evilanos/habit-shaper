# Habit Shaper

Track habits you want to **build** (meditate, read, run) and habits you want to
**break** (smoking, doomscrolling). You get daily check-ins, streaks, a weekly
completion rate, goals linked to habits, and insights over 7, 30 or 90 days.
It installs on a phone's home screen as a **PWA** and keeps opening when the
phone is offline.

| Layer    | Stack |
|----------|-------|
| Backend  | Go 1.23, chi router, pgx (PostgreSQL), JWT (HS256), bcrypt, `log/slog` |
| Frontend | Vue 3 (Composition API, `<script setup>`), TypeScript, Pinia, Vue Router, Vite |
| Mobile   | PWA via `vite-plugin-pwa` (Workbox): manifest, offline app shell, cached reads, install & update prompts |
| Database | PostgreSQL 17 |
| Runtime  | Docker Compose: `db`, `api` (distroless, non-root), `web` (nginx serves the SPA and proxies `/api`) |

## Quick start

You need only Docker.

```bash
docker compose up --build
```

Open <http://localhost:5180>. The schema migrates itself when the API boots.

To start with a populated demo account (`demo@habitshaper.test` / `demo1234`):

```bash
SEED_DEMO_DATA=true docker compose up --build          # bash
$env:SEED_DEMO_DATA="true"; docker compose up --build   # PowerShell
```

The demo data is uneven on purpose: streaks of different lengths, recent slips,
and no perfect week. The screens look the way they would after real use.

```bash
docker compose down      # stop, keep data
docker compose down -v   # stop and wipe the database
```

### Installing on a phone

The PWA installs only from a **secure origin**: HTTPS, or `localhost`.

**For real use, deploy to a VPS:** [`docs/05-deployment.md`](docs/05-deployment.md)
explains every step. Caddy gets the HTTPS certificate automatically, it works
without owning a domain via sslip.io, and the database is backed up daily:

```bash
docker compose -f compose.yml -f compose.prod.yml up -d --build
```

For a quick test from your own machine, a tunnel such as
`cloudflared tunnel --url http://localhost:5180` also works. Then:

- **Android / Chrome:** an *Install Habit Shaper* banner appears in the app,
  or use the browser menu → *Install app*.
- **iOS / Safari:** Share → *Add to Home Screen*. The app shows this hint
  itself, because Safari never fires an install event.

Once it is installed, the app opens full-screen and its shell loads offline.
The last-synced habits, goals and insights stay readable offline. Check-ins
still work offline. They are saved on the device, marked *not synced*, and
sent as soon as the connection or the server is back. Creating or editing
habits and goals needs a connection.
When a new version is deployed, the app asks before it reloads. It never
reloads while someone is in the middle of a form.

## Daily reminders

Each habit can have a reminder time. Turn reminders on per device under
Profile → Reminders, then use *Send a test* to check that notifications
arrive. Reminders go out at the habit's local time, in the app's language.
A build habit that is already checked that day is skipped.

To get reminders on a phone, the app must be served over HTTPS and installed.
On iPhone it must be added to the Home Screen, which needs iOS 16.4 or later.
The design is described in
[`docs/01-architecture.md`](docs/01-architecture.md#reminders-web-push).

## Languages

The app is available in **Bahasa Indonesia** and **English**. It follows the
device language on first run, and the choice can be changed under
Profile → Language, where it is remembered per device.

- **UI text** lives in `apps/web/src/i18n/en.ts` and `id.ts`. `id.ts` is typed
  against `en.ts`, so a missing key is a compile error. `tests/i18n.test.ts`
  also checks three things: every key exists in both catalogs, placeholders
  match, and no Indonesian string is an untranslated English copy.
- **Dates** ("Rab, 16 Des") are formatted with `Intl` in the active language.
- **API error messages** are translated by the server from `Accept-Language`,
  which the client always sends (`internal/transport/httpapi/i18n.go`).
  Services keep writing English, and that English doubles as the message key.
  Error **codes** stay English, because clients branch on them.
  `i18n_test.go` scans the service and transport sources and fails when a new
  message has no Indonesian entry.

To add a language: copy `id.ts`, add the locale to `LOCALES` in
`src/i18n/index.ts`, and add a catalog to `i18n.go`.

## Development without Docker

```bash
docker compose up db -d   # or any PostgreSQL 14+
cd apps/api && go run ./cmd/api                 # :8080, uses DATABASE_URL
cd apps/web && npm install && npm run dev       # :5173, proxies /api to :8080
```

If the database is not on `localhost:5432`, set `DATABASE_URL` for the API
(`postgres://habit:habitpassword@localhost:5432/habit_shaper?sslmode=disable`)
and publish the db port. The service worker is disabled in `vite dev`. Use
`npm run build && npm run preview` to test PWA behaviour.

## Tests

```bash
cd apps/api && go test ./...     # domain rules + full HTTP stack on an in-memory store
cd apps/web && npm test          # date maths, history grid, API client, HabitCard
cd apps/web && npm run typecheck
```

### Repository tests against real PostgreSQL

The SQL in `internal/repository/postgres` is tested against a real database.
The tests **drop and re-create the `public` schema**, so point them only at a
throwaway database:

```bash
docker network create habit-test
docker run -d --name habit-test-db --network habit-test \
  -e POSTGRES_PASSWORD=test -e POSTGRES_DB=habit_test postgres:17-alpine
docker run --rm --network habit-test -v "$PWD/apps/api:/src" -w /src \
  -e TEST_DATABASE_URL="postgres://postgres:test@habit-test-db:5432/habit_test?sslmode=disable" \
  golang:1.23-alpine go test -count=1 ./internal/repository/postgres/
docker rm -f habit-test-db && docker network rm habit-test   # clean up
```

With Go and a local database, `TEST_DATABASE_URL=... go test ./...` is enough.
Without `TEST_DATABASE_URL` these tests skip locally and say so. Under CI they
**fail** instead, because a green build that tested nothing is worse than a
red one. CI provides PostgreSQL as a service container.

The tests cover:

- migrations that are idempotent when run twice
- `token_version` bumps
- deleting a user cascades to everything they own
- `DATE` round trips that do not drift by a day
- partial `UPDATE` versus explicit `null`
- idempotent upsert of a day's log
- inclusive date ranges
- the enum status filter
- that every query refuses another user's id

### HTTP tests

The API's HTTP tests run the real router, middleware, JWT and services. Only
the database is replaced, by `internal/repository/memory`, which follows the
same ownership and uniqueness rules as the PostgreSQL repositories. The tests
cover:

- registration and login errors that do not reveal whether an email exists
- 404 (never 403) when a user touches another user's habit, log or goal
- idempotent check-ins
- habit type that cannot change
- goals that stay achieved after a later slip
- insights that count a habit only from the day it was created
- account deletion that ends the session
- rate limiting on login

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `POSTGRES_DB` / `POSTGRES_USER` / `POSTGRES_PASSWORD` | `habit_shaper` / `habit` / `habitpassword` | Database |
| `APP_ENV` | `development` | `production` refuses to boot with the dev JWT secret |
| `JWT_SECRET` | `dev-only-secret-change-me` | Token signing key, ≥16 chars. **Change outside local use.** |
| `JWT_TTL` | `168h` | Session length |
| `SEED_DEMO_DATA` | `false` | Insert the demo account on boot (idempotent) |
| `VAPID_PUBLIC_KEY` / `VAPID_PRIVATE_KEY` | *(empty)* | Web Push signing keys. Empty means a pair is generated on first boot and stored in the database |
| `VAPID_SUBJECT` | `mailto:reminders@habitshaper.app` | Contact that push services see. Use a real address in production |
| `REMINDERS_ENABLED` | `true` | Run the reminder scheduler in this API process |
| `WEB_PORT` | `5180` | Host port for the app |
| `CORS_ALLOWED_ORIGINS` | *(empty)* | API only. Needed only when the SPA is served from another origin |

Copy `.env.example` to `.env` to override. No secret is committed.

## Project layout

```
compose.yml
apps/api/                         Go — clean architecture, dependencies point inward
  cmd/api/main.go                 composition root: config → db → repos → services → HTTP
  internal/domain/                entities, calendar Date type, streak & goal rules (pure, no I/O)
  internal/service/               use cases + the ports (interfaces) they need
  internal/repository/postgres/   pgx implementation, embedded SQL migrations
  internal/repository/memory/     in-memory implementation for tests
  internal/transport/httpapi/     chi router, middleware, handlers, DTOs
  internal/platform/security/     bcrypt + JWT adapters
  internal/config/                env parsing, fails fast listing every problem
  internal/seed/                  demo data
apps/web/                         Vue 3 PWA
  src/api/                        fetch client, endpoint functions, contract types
  src/stores/                     Pinia: auth, habits, goals
  src/composables/                useToday, useOnline, useForm, useToast
  src/lib/                        pure date + history-grid helpers (unit-tested)
  src/views/ src/components/      screens and UI pieces
  src/styles/tokens.css           the design system (light + dark)
  scripts/make-icons.mjs          generates the PWA icons, no image tooling needed
docs/                             architecture, data model, API contract
```

## Design decisions worth knowing

- **Streaks are derived, never stored.** `habit_logs` holds one row per habit
  per day and is the only source of truth. A stored counter would have to be
  recomputed on every backfill, undo, delete and slip.
- **Days are calendar days, not timestamps.** The client sends its local
  `today`. The server stores `DATE`s and does day arithmetic on an integer day
  type, so a user in UTC+7 does not roll over to the next day at 07:00.
- **A habit's start day is the user's day.** `habits.created_on` stores the
  client's calendar day. It is not taken from a UTC timestamp, which can fall
  on a different day for users far from UTC.
- **Ownership is enforced in SQL.** Every query filters by `user_id`. Another
  user's resource returns 404, so the API never confirms that an id exists.
- **Layers stay separate.** Handlers do HTTP only. Services hold the rules and
  never see `http` or `pgx`. Repositories hold the SQL and never return HTTP
  errors.

See [`docs/`](docs/) for the full reasoning.

## Known advisories

`npm audit` in `apps/web` reports moderate advisories in `minimatch` and
`editorconfig`. Both are pulled in only at build time, by `vite-plugin-pwa` and
`vue-tsc`. Neither ships in the nginx image, which contains only static files.
The suggested `--force` fix downgrades `vite-plugin-pwa` a major version, so
it was not applied.

## Deliberately out of scope

The following are left out on purpose:

- Email verification and password reset
- Refresh-token rotation
- Horizontal scaling: the login rate limiter is in-memory and would need a
  shared store

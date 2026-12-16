# Architecture

## Shape

```
phone / browser (PWA, service worker)
        │  same origin
        ▼
  web  nginx:alpine ── serves the Vue build, proxies /api/*        :5180 → 80
        │  frontend network
        ▼
  api  Go binary on distroless (non-root)                           :8080, not published
        │  backend network (internal: no route out)
        ▼
  db   postgres:17-alpine, named volume
```

The browser only talks to `web`. There is therefore no CORS and no build-time
API URL. The API publishes no port, so the `X-Real-IP` header that nginx sets
is trustworthy for rate limiting.

## Backend: clean architecture

Dependencies point inward:

```
transport/httpapi ─┐
repository/postgres├──▶ service ──▶ domain
platform/security ─┘   (ports.go)
```

| Package | Owns | Must not |
|---|---|---|
| `domain` | Entities, `Date`, `ComputeStats`, goal progress, typed `domain.Error` | Do I/O, read the clock, or import anything below it |
| `service` | Use cases, validation, ownership decisions, and the repository/crypto **interfaces** (`ports.go`) | Import `net/http` or `pgx` |
| `repository/postgres` | SQL, migrations, translating driver errors into `domain.ErrNotFound` / `ErrDuplicate` | Make business decisions |
| `transport/httpapi` | Routing, decoding, mapping `domain.Kind` to a status code, DTOs | Hold business rules |
| `cmd/api` | Wiring only | Contain logic |

The service layer depends on interfaces, so tests can swap PostgreSQL for
`repository/memory` and run the whole HTTP stack in milliseconds.

**Errors.** A service returns either a `*domain.Error` (validation, not found,
conflict, unauthorized) or an unexpected error. The transport layer renders
the first kind with its own message and `fields`. The second kind is logged
in full and returned to the client only as a generic `500 INTERNAL_ERROR`.

**Time.** Services receive a `Clock` and the client's `today`. Nothing in
`domain` reads the clock. Date-bound rules, such as "today may be at most one
day ahead of the server's UTC date", are therefore testable.

**Boot.** The API connects to the database and retries with backoff. It then
applies the embedded migrations in filename order, each in its own
transaction, under a PostgreSQL advisory lock, so two replicas booting together
take turns. It seeds demo data if asked, serves HTTP, and shuts down gracefully
on SIGTERM. Because the runtime image is distroless and has no curl, the
binary is its own healthcheck: `api healthcheck`.

## Frontend

- **Vue 3 + `<script setup>` + TypeScript (strict, `noUncheckedIndexedAccess`).**
- **Pinia stores** hold server state per domain. A check-in updates the one
  affected card from the response, so it does not refetch the list. Goals are
  always refetched, because their progress is derived on the server.
- **Optimistic toggle with rollback.** Today's check-in flips instantly and
  reverts if the server refuses. A pending set ignores double taps.
- **`useToday()`** re-reads the local day on focus, on visibility change and
  every minute. An installed PWA left open overnight therefore never marks
  yesterday.
- **Pure helpers** (`lib/dates.ts`, `lib/weeks.ts`) hold every awkward
  calendar case, and they are unit-tested without Vue.
- **No UI framework.** All styling comes from one token file with light and
  dark themes, which keeps the bundle around 50 kB gzipped.

### PWA

| Concern | Approach |
|---|---|
| Install | Web manifest with standalone display, theme colour, 192/512/maskable icons, and shortcuts. An in-app install banner appears on `beforeinstallprompt`, and an iOS "Add to Home Screen" hint is shown on Safari. |
| Offline shell | Workbox precaches the built assets. `navigateFallback` serves `index.html` for client routes, but never for `/api/*`. |
| Offline data | `GET /api/*` uses **NetworkFirst** with a 4 s timeout and the `api-reads` cache. Auth endpoints and mutations are never cached. |
| Offline check-ins | Queued on the device (`src/offline/outbox.ts`) and synced later. See "Offline check-ins" below. Other writes (habits, goals, profile) need a connection. |
| Updates | `registerType: 'prompt'`: a new version shows *Reload / Later* and the app checks for updates hourly. nginx serves `sw.js` with `no-store`. |
| Privacy | Signing out deletes the `api-reads` cache, so on a shared phone the next person cannot read the previous user's data offline. |
| Mobile UX | Bottom tab bar (a side rail on wide screens), bottom sheets built on `<dialog>`, `safe-area-inset` padding, 44 px+ touch targets, 16 px inputs (no iOS zoom), and `prefers-reduced-motion`. |

## Offline check-ins

Every check-in goes through one path, `habits.logDay(habit, day, op)`. That
path covers today's toggle, an amount, and a corrected past day. When the
request cannot reach the API, the operation goes to an **outbox** in
`localStorage` and the predicted result stays on screen.

- **What counts as unreachable.** No network, a 15 s client timeout, or a
  502/503/504 from nginx, which means the API is down or restarting. nginx
  uses `proxy_connect_timeout 5s`, so a stopped API fails in seconds rather
  than after a minute. A real refusal (400/404/409) is *not* queued: the
  check-in is rolled back and the error is shown.
- **Safe to replay.** Operations are absolute ("mark this day", "unmark
  it", "total = 2750"), never increments. Sending one late or twice gives
  the same result.
- **Coalesced and ordered.** One operation per habit and day, and the
  latest wins. A new action moves to the end of the queue. While a habit
  still has queued operations, later ones for it queue too, so nothing
  overtakes them. Each entry has a monotonic sequence number. A timestamp
  was tried first and lost an "unmark" that landed in the same millisecond
  as the "mark" in flight; a test now covers that case.
- **The right day.** The day is captured when the user acts. A check-in at
  23:50 that syncs the next morning still lands on the day before. Stats in
  the reply are computed for the moment of sending.
- **When it syncs.** When the device reconnects, when the app returns to the
  foreground, when the session is restored on launch, when the local day
  changes, and every 30 s while anything is queued. The last trigger covers
  a server that was down while the phone stayed online, which fires no
  event. Operations the server refuses are dropped with a message rather
  than retried forever.
- **No duplicated rules.** Offline, the card shows the predicted log and a
  *not synced* badge, but the streak is not recomputed on the device. It
  updates once the server has scored the day, so the app and the API can
  never show different numbers.
- **Accounts.** Queued operations carry the user id. Signing out tries one
  last sync, then drops that user's queue, so it is never sent under someone
  else's session.
- **Why not Background Sync.** The service worker API can replay requests
  with the app closed, but iOS does not support it. An app-level queue
  behaves the same in every browser.

## Reminders (Web Push)

```
scheduler (API, every minute) ──ClaimDue──▶ PostgreSQL
        │ one notification per user, listing that user's due habits
        ▼
PushSender (VAPID-signed, aes128gcm) ──▶ push service (FCM / Apple / Mozilla) ──▶ device service worker
```

- **When a reminder is due.** Each habit may have a `reminder_time` in the
  user's local wall-clock time. The device reports `users.timezone` and
  `users.locale` on launch, so the server can tell when it is 07:00 in
  Jakarta and word the notification in Indonesian.
- **What gets sent.** A build habit already checked that day is not reminded.
  A break habit is always reminded, as encouragement. Habits due in the same
  tick are grouped into one notification per user.
- **Exactly once.** `ClaimDue` is a single SQL statement whose
  `INSERT INTO reminder_deliveries ... ON CONFLICT DO NOTHING RETURNING` is
  the claim. Two ticks, or two API replicas, can never send the same reminder
  for the same local day.
- **Missed ticks.** A reminder up to 10 minutes late is still sent, which
  covers restarts and deploys. Anything later is skipped as noise. The query
  also looks at yesterday's local date, so a 23:58 reminder is not lost to a
  tick at 00:03.
- **Dead devices.** A 404/410 from the push service deletes that subscription.
  Signing out unsubscribes the device as well, so on a shared phone the next
  person does not receive the previous user's reminders.
- **Keys.** The VAPID key pair comes from the environment, or is generated
  once and stored in `app_settings`. Changing it would silently break every
  existing subscription, so it must survive restarts.
- **Testing.** The scheduler runs against a fake clock and a fake sender, the
  SQL runs against real PostgreSQL (time zones, midnight, claim-once), and
  the sender runs against a TLS fake push service. The tests check that the
  payload is encrypted, the VAPID signature is present, and 410 is reported
  as gone.
- **Platform limits.** iOS delivers Web Push only to an app added to the Home
  Screen (16.4+), and the Profile screen says so. Delivery itself depends on
  the browser's push service and the phone's notification settings, which
  the app cannot control.

## Security notes

- Passwords use bcrypt at cost 12 and are capped at 72 bytes. The cap is
  explicit because bcrypt silently ignores anything longer.
- Tokens are JWT HS256. `alg` is pinned, and issuer and expiry are required.
- Sessions are revocable. Each token carries the user's `token_version`, and
  `requireAuth` compares it with the database on every request (one
  primary-key lookup). Changing the password or choosing "sign out other
  devices" bumps the version, which kills every older token at once without
  a blocklist.
- Logging in with an unknown email still computes a hash, so response timing
  does not reveal which accounts exist.
- Login and registration are rate-limited to 10 requests per minute per IP.
- Request bodies are capped at 64 kB in the API and 100 kB in nginx.
- The token is stored in `localStorage`. An httpOnly cookie would resist XSS
  better, but would then need CSRF protection. This trade-off is recorded
  here so it reads as a decision.

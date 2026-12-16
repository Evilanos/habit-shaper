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
| Offline writes | Disabled, with an offline strip. Silently queueing a check-in would show a streak the server has not confirmed. |
| Updates | `registerType: 'prompt'`: a new version shows *Reload / Later* and the app checks for updates hourly. nginx serves `sw.js` with `no-store`. |
| Privacy | Signing out deletes the `api-reads` cache, so on a shared phone the next person cannot read the previous user's data offline. |
| Mobile UX | Bottom tab bar (a side rail on wide screens), bottom sheets built on `<dialog>`, `safe-area-inset` padding, 44 px+ touch targets, 16 px inputs (no iOS zoom), and `prefers-reduced-motion`. |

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

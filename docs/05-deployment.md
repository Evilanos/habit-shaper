# Deploying to a VPS with HTTPS

This guide goes from an empty Linux server to Habit Shaper installed on your
phone. HTTPS is required: browsers only install a PWA and only deliver Web
Push from a secure origin.

```
phone ──HTTPS──▶ Caddy :443 (certificates, HTTP→HTTPS) ──▶ nginx (web) ──▶ Go API ──▶ PostgreSQL
                                                                              └─▶ daily backup → ./backups
```

**You need:**

- A VPS with Ubuntu 22.04 or 24.04. 1 vCPU, 1 GB RAM and 10 GB disk is
  plenty for a few hundred users.
- Its public IPv4 address.
- An email address, for Let's Encrypt expiry notices and the push-service
  contact.

**You don't need a domain yet.** [sslip.io](https://sslip.io) turns an IP into
a hostname: `203-0-113-10.sslip.io` resolves to `203.0.113.10`, and Let's
Encrypt issues real certificates for it. When you buy a domain later, see
[Moving to your own domain](#moving-to-your-own-domain).

## 1. Prepare the server

SSH in as root (or a sudo user) and run:

```bash
# Docker Engine + the compose plugin, from Docker's own repository
curl -fsSL https://get.docker.com | sh

# Firewall: SSH and web only
ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
ufw allow 443/udp      # HTTP/3
ufw --force enable

docker compose version  # must be v2.24 or newer (for `!reset` in compose.prod.yml)
```

Most VPS providers also have a firewall in their web console. If yours does,
open ports 80 and 443 there too.

## 2. Get the code

```bash
git clone https://github.com/Evilanos/habit-shaper.git
cd habit-shaper
```

## 3. Configure

Create `.env` in the repository root. It is git-ignored: never commit it.

```bash
IP=$(curl -s https://ipv4.icanhazip.com)
cat > .env <<EOF
DOMAIN=${IP//./-}.sslip.io
ACME_EMAIL=you@example.com
VAPID_SUBJECT=mailto:you@example.com
POSTGRES_PASSWORD=$(openssl rand -hex 24)
JWT_SECRET=$(openssl rand -hex 32)
EOF
cat .env    # check DOMAIN looks like 203-0-113-10.sslip.io, and fix the emails
```

| Variable | Notes |
|---|---|
| `DOMAIN` | The hostname Caddy gets a certificate for |
| `ACME_EMAIL` | Let's Encrypt contact, used for expiry warnings |
| `VAPID_SUBJECT` | Contact that push services see. Apple rejects placeholder addresses |
| `POSTGRES_PASSWORD`, `JWT_SECRET` | Random secrets. Keep a copy somewhere safe |
| `BACKUP_KEEP_DAYS` | Optional. How many days of backups to keep; default 14 |

`compose.prod.yml` refuses to start while any required value is missing. The
API refuses to start with the development JWT secret.

## 4. Start

```bash
docker compose -f compose.yml -f compose.prod.yml up -d --build
docker compose -f compose.yml -f compose.prod.yml ps
```

The first build takes a few minutes. Caddy then obtains the certificate,
usually within a minute. To watch it:

```bash
docker compose -f compose.yml -f compose.prod.yml logs -f caddy   # look for "certificate obtained successfully"
```

Open `https://<your DOMAIN>`. The padlock should show a valid certificate.

> Tip: put the long command in an alias, e.g.
> `alias hs='docker compose -f compose.yml -f compose.prod.yml'`. Then `hs ps`,
> `hs logs -f api` and `hs up -d --build` work as you would expect.

## 5. Install on your phone

1. Open `https://<your DOMAIN>` and create your account.
2. **Android (Chrome):** tap *Install Habit Shaper* in the banner, or use the
   menu → *Install app*.
   **iPhone (Safari):** tap Share → *Add to Home Screen*, then open the app
   **from the Home Screen icon**. iOS delivers notifications only to an
   installed app.
3. In the app, go to **Profile → Reminders → Turn on reminders**, allow
   notifications, then tap **Send a test**. A notification should arrive
   within seconds.
4. Give a habit a reminder time. It fires at that time in your phone's
   timezone, which the app reports automatically.

## Updating

```bash
cd habit-shaper
git pull
docker compose -f compose.yml -f compose.prod.yml up -d --build
```

Database migrations run automatically when the API starts. Open apps show a
**"A new version is ready → Reload"** banner. Offline check-ins queued on
phones in the meantime sync after the update.

## Backups

The `backup` service writes `backups/habit_shaper-YYYY-MM-DD_HHMM.sql.gz`
on start and then every 24 hours, keeping the last `BACKUP_KEEP_DAYS`.
Each dump includes the Web Push key pair (`app_settings`), so a restored
server keeps delivering to phones that already subscribed.

**Backups on the same server do not survive losing the server.** Copy them
somewhere else regularly, for example from your own computer:

```bash
rsync -av root@<server-ip>:habit-shaper/backups/ ./habit-shaper-backups/
```

### Restoring

Always try a restore into a scratch database first:

```bash
F=backups/habit_shaper-2026-12-16_0731.sql.gz        # pick a file
docker compose -f compose.yml -f compose.prod.yml exec db createdb -U habit restore_check
gunzip -c "$F" | docker compose -f compose.yml -f compose.prod.yml exec -T db psql -q -U habit -d restore_check
docker compose -f compose.yml -f compose.prod.yml exec db psql -U habit -d restore_check -c "SELECT count(*) FROM users"
docker compose -f compose.yml -f compose.prod.yml exec db dropdb -U habit restore_check
```

To replace the live database (this **discards everything since the backup**):

```bash
docker compose -f compose.yml -f compose.prod.yml stop api
docker compose -f compose.yml -f compose.prod.yml exec db dropdb -U habit habit_shaper
docker compose -f compose.yml -f compose.prod.yml exec db createdb -U habit habit_shaper
gunzip -c "$F" | docker compose -f compose.yml -f compose.prod.yml exec -T db psql -q -U habit -d habit_shaper
docker compose -f compose.yml -f compose.prod.yml start api
```

This procedure was tested before it was written down. A dump taken from the
running stack restored with its users and all six migrations intact.

## Moving to your own domain

1. At your DNS provider, add an **A record**: `habits.example.com` → your
   server's IP. Wait until `ping habits.example.com` shows that IP.
2. Change `DOMAIN=habits.example.com` in `.env`.
3. Run `docker compose -f compose.yml -f compose.prod.yml up -d caddy`.
   Caddy fetches the new certificate itself.

A new hostname is a new origin to the browser. Users sign in again,
re-install the app from the new address, and turn reminders on again on each
device. Accounts, habits and history are unaffected. Old subscriptions on the
sslip.io address are pruned automatically the first time a push to them fails.

## Troubleshooting

| Symptom | Check |
|---|---|
| Browser shows a certificate error | `logs caddy`. Ports 80 and 443 must be reachable from the internet (VPS console firewall as well as `ufw`). sslip.io needs the IP in `DOMAIN` to be this server's public IP. |
| `required variable ... is missing` | A value is missing in `.env`. |
| API keeps restarting | `logs api`. A configuration problem is reported in one line, e.g. the JWT secret. |
| "Send a test" says "Turn on reminders on this device first" | Turn reminders on in Profile first. On iPhone, the app must be opened from the Home Screen. |
| Reminders arrive at the wrong time | Open the app once on the phone. It reports its timezone on launch. |

## What this setup is, and isn't

It is a single-server deployment. Everything runs on one VPS, backups are
daily, and the login rate limiter is in memory. Running several API
replicas, or a hosted PostgreSQL with point-in-time recovery, is the next
step up, and is out of scope here.

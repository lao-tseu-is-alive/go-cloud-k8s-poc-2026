# Goéland on a Linux server with systemd (demo)

These files serve the **synthetic public demo** ([docs/DEMO_SCRIPT.md](../../docs/DEMO_SCRIPT.md))
on a single Linux server, from the release binary only: no Go toolchain, no repository checkout.
The server runs as a systemd service; a second, one-shot service regenerates the demo, by hand
(the equivalent of `scripts/demo_seed.sh -r`) or every night with a timer.

| File | Installed as | Role |
| --- | --- | --- |
| `install.sh` | (run from this directory) | Installs or upgrades everything below, then generates the demo |
| `goeland.service` | `/etc/systemd/system/goeland.service` | The server, as the runtime role, in demo mode |
| `goeland-demo-reset.service` | `/etc/systemd/system/goeland-demo-reset.service` | Stops the server, recreates the demo, starts the server again |
| `goeland-demo-reset.timer` | `/etc/systemd/system/goeland-demo-reset.timer` | Optional: the reset every night at 03:30 Swiss time |
| `goeland-demo-recreate-db` | `/usr/local/sbin/goeland-demo-recreate-db` | Root step of the reset: drop and recreate the demo database, empty its documents |
| `config.env.sample` | `/etc/goeland/config.env` | Settings of the server (runtime role) |
| `seed.env.sample` | `/etc/goeland/seed.env` | Settings of the reset (schema owner) |

## How it works

- **Two database roles** (GLD-046, [PRODUCTION_READINESS.md](../../docs/PRODUCTION_READINESS.md)):
  the server runs as `goeland_app`, which reads and writes rows but changes no schema
  (`GOELAND_DB_MIGRATE=verify`); the reset runs `demo-seed` and `migrate` as `goeland_owner`, the
  schema owner. `demo-seed` must be the owner: it applies the migrations and re-dates the generated
  history to the story times.
- **No PostgreSQL password for root:** `goeland-demo-recreate-db` creates the database as the
  `postgres` OS user over the local socket (peer authentication), owned by `goeland_owner`, with the
  extensions the migrations need. Only `goeland_owner` and `goeland_app` have passwords, in the two
  env files.
- **The reset** (`systemctl start goeland-demo-reset`): `Conflicts=goeland.service` stops the
  server; the root step drops the database (only if it carries the demo marker `demo_dataset`, like
  `scripts/demo_seed.sh -r`) and empties the documents (only under `/var/lib/goeland/demo_documents`);
  `demo-seed` generates the demo as the `goeland` user, so the server owns its documents; `migrate`
  grants the runtime role; `OnSuccess=goeland.service` starts the server again (systemd 249 or
  later). A failed reset leaves the server stopped: read `journalctl -u goeland-demo-reset`.
- **Demo mode** (`GOELAND_AUTH_MODE=demo`): the sign-in screen lists the demo users and needs no
  password; the server refuses to start on a database `demo-seed` did not generate, so real data is
  never served this way.

## Install

Prerequisites: PostgreSQL with PostGIS (`postgresql-16-postgis-3` or similar) on the same server,
systemd 249 or later, and the release binary from
[GitHub Releases](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/releases).

Copy this directory to the server (a clone of the repository, or just these files), download the
release binary next to `install.sh` and check it against the release's `SHA256.txt`:

```bash
VERSION=v0.35.0   # the release to install
BASE=https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/releases/download/${VERSION}
curl -fsSLO "${BASE}/goeland-server-linux-amd64.tar.gz" -O "${BASE}/SHA256.txt"
sha256sum --check --ignore-missing SHA256.txt
tar -xzf goeland-server-linux-amd64.tar.gz

sudo ./install.sh            # French demo, profile from seed.env (demo)
journalctl -u goeland-demo-reset -f   # in another terminal, to follow the generation
```

Options of `install.sh`:

| Option | Effect |
| --- | --- |
| `-b <binary>` | The binary to install (default: `goeland-server-linux-amd64` next to the script, else the one already installed) |
| `-l fr\|en\|de` | Demo language, written only into env files the script creates (default `fr`) |
| `-t` | Also enable the nightly reset timer (03:30) |
| `-n` | Install only: do not generate the demo nor start the server |

`install.sh` is idempotent; it:

- installs the binary;
- creates the `goeland` user and its directories;
- creates the two database roles with random passwords. They are written into `/etc/goeland/*.env` and never printed;
- installs the env files and the units;
- runs the reset, which generates the demo and starts the server.

Whatever already exists is kept: a user, a directory, a role, or an env file. A role that existed
before the script ran has a password the script cannot know. In that case, it stops and asks you to
set that password in the env file. `-n` installs without generating the demo.

The same steps by hand:

```bash
# 1. The binary and the service user
install -m 755 goeland-server-linux-amd64 /usr/local/bin/
groupadd --system goeland
useradd --system --no-create-home --shell /usr/sbin/nologin --gid goeland goeland
install -d -o goeland -g goeland -m 750 /var/lib/goeland /var/lib/goeland/demo_documents

# 2. The database roles (once)
sudo -u postgres psql -c "CREATE ROLE goeland_owner LOGIN PASSWORD '<owner-password>';"
sudo -u postgres psql -c "CREATE ROLE goeland_app LOGIN PASSWORD '<app-password>';"

# 3. The settings: copy the samples, replace the placeholders
install -d -m 750 -g goeland /etc/goeland
install -m 640 -g goeland config.env.sample /etc/goeland/config.env
install -m 600 seed.env.sample /etc/goeland/seed.env
editor /etc/goeland/config.env /etc/goeland/seed.env

# 4. The units and the root step
install -m 750 goeland-demo-recreate-db /usr/local/sbin/
install -m 644 goeland.service goeland-demo-reset.service goeland-demo-reset.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable goeland.service

# 5. Generate the demo; the server starts once it is ready
systemctl start goeland-demo-reset.service
journalctl -u goeland-demo-reset -f
```

## Reverse proxy

The server listens on `127.0.0.1:8080` only: put a TLS reverse proxy in front of it. It sets its own
security headers (CSP, `X-Frame-Options`, ...); the proxy adds TLS, HSTS and allows uploads as large
as `GOELAND_MAX_UPLOAD_BYTES` (100 MiB by default, nginx refuses more than 1 MB unless told). With
nginx and a Let's Encrypt certificate (`certbot --nginx`):

```nginx
server {
    listen 443 ssl;
    server_name demo.example.org;
    server_tokens off;
    add_header Strict-Transport-Security "max-age=31536000" always;
    client_max_body_size 100m;

    location / {
        proxy_pass http://127.0.0.1:8080/;   # not localhost: it may resolve to ::1 first
    }
    # ssl_certificate ... (managed by certbot)
}
```

## Agent endpoint (MCP)

With `GOELAND_MCP_ENABLED=true` (demo mode only, GLD-097) an AI agent works in the demo as one demo
user through the Model Context Protocol: `https://demo.example.org/mcp/<user>`, the user being a
key of the sign-in list (`bruno`, `emma`, `chloe`, ...). It reads what that user may read and
changes nothing by itself: it writes draft timeline entries, marked « Rédigé par l'assistant », that
a person validates or withdraws, and proposes tasks, links and circulation answers (GLD-030) that a
person accepts, possibly edited, or rejects in the application. With `GOELAND_DEMO_RESET_AT` set to
the timer's time, the banner and the agent's instructions say the demo is erased every night.
Rate-limit it in nginx and keep the upstream `Host` (nginx's
default): the endpoint refuses a public `Host` arriving on 127.0.0.1.

```nginx
# in the http block, e.g. /etc/nginx/conf.d/goeland-mcp.conf
limit_req_zone $binary_remote_addr zone=goeland_mcp:10m rate=60r/m;

# in the server block, beside location /
location /mcp/ {
    limit_req zone=goeland_mcp burst=30 nodelay;
    proxy_pass http://127.0.0.1:8080;   # no proxy_set_header Host
    proxy_buffering off;
}
```

To use it: in claude.ai, Settings › Connectors › add a custom connector with that URL (no
authentication); in Claude Code, `claude mcp add --transport http goeland-bruno
https://demo.example.org/mcp/bruno`.

## Notification e-mails (Mailpit)

The demo notifies its users (GLD-102): an employee of a task given to them or to a unit they
dispatch (Chloé for Voirie and Éclairage public) and of a citizen's answer, a citizen of what is
shared with them and of the acknowledgement of their filing. A visitor always sees them under the
bell of the app bar. The e-mails are optional and, in demo mode, **never leave the machine**: the
server refuses any SMTP relay that is not on the loopback interface (`127.0.0.1`, `::1`,
`localhost`).

**[Mailpit](https://mailpit.axllent.org)** (MIT licence, one static binary) is the relay to put
there: an SMTP server that accepts every message and delivers none, and a web page that shows what
it caught. With it, the demo's e-mails (the demo users and citizens all have invented addresses in
`example.ch`) can be read without any risk of reaching a real mailbox.

### 1. Install the binary

Take the latest release from <https://github.com/axllent/mailpit/releases> (v1.34.1 when this was
written) and check the archive against the SHA-256 GitHub shows beside each asset of the release
(or `curl -s https://api.github.com/repos/axllent/mailpit/releases/latest`, field `digest`):

```bash
MAILPIT_VERSION=v1.34.1
MAILPIT_SHA256=<sha256 of mailpit-linux-amd64.tar.gz, from the release page>
cd "$(mktemp -d)"
curl -fLO "https://github.com/axllent/mailpit/releases/download/${MAILPIT_VERSION}/mailpit-linux-amd64.tar.gz"
echo "${MAILPIT_SHA256}  mailpit-linux-amd64.tar.gz" | sha256sum -c -   # must print: OK
tar -xzf mailpit-linux-amd64.tar.gz mailpit
install -o root -g root -m 755 mailpit /usr/local/bin/mailpit
mailpit version
```

(`mailpit-linux-arm64.tar.gz` on an ARM server.) Never pipe an install script from the Internet
into a shell as root: the checked archive is enough.

### 2. Run it as a service, on loopback only

A dedicated system user, its messages kept in a small database under `/var/lib/mailpit` (the
newest 2,000; older ones are dropped):

```bash
useradd --system --home-dir /var/lib/mailpit --shell /usr/sbin/nologin mailpit
install -d -o mailpit -g mailpit -m 750 /var/lib/mailpit

cat > /etc/systemd/system/mailpit.service <<'EOF'
[Unit]
Description=Mailpit, catches the e-mails of the Goéland demo
After=network.target

[Service]
User=mailpit
Group=mailpit
ExecStart=/usr/local/bin/mailpit --smtp 127.0.0.1:1025 --listen 127.0.0.1:8025 \
  --database /var/lib/mailpit/mailpit.db --max 2000
Restart=on-failure
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=/var/lib/mailpit

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now mailpit
ss -ltnp | grep mailpit      # both ports on 127.0.0.1 only: 1025 (SMTP) and 8025 (web page)
```

Both addresses must stay on `127.0.0.1`: SMTP on a public address would let anyone fill the
catcher, and the page shows every caught e-mail.

### 3. Point the server at it

In `/etc/goeland/config.env` (the sample has these lines commented out):

```bash
GOELAND_SMTP_HOST=127.0.0.1
GOELAND_SMTP_PORT=1025
GOELAND_SMTP_FROM=Goeland demo <noreply@demo.example.org>
GOELAND_NOTIFY_LANG=fr
# The e-mails link to the public address, by the case's reference (they survive the nightly reset).
GOELAND_PUBLIC_URL=https://demo.example.org
```

No `GOELAND_SMTP_USER` nor `_PASSWORD`: Mailpit asks for none, and the server speaks plain SMTP
to it only because it is on loopback (it requires STARTTLS from any other relay). Then:

```bash
systemctl restart goeland
journalctl -u goeland -n 20   # no error about GOELAND_SMTP_*
```

### 4. Try it

1. In the demo, sign in as **M. Tutu** (citizen) and file a request « Signaler un problème sur la
   voie publique ».
2. Within 15 seconds Mailpit holds two e-mails: the acknowledgement to `jean.tutu@example.ch`, and
   « Une tâche a été confiée à votre unité » to `chloe.bonvin@example.ch` (dispatcher of Voirie).
   Their subject carries the reference and the title of the request; their link opens the request
   (`/portail/demandes/ref/SIG/...`) or the case (`/cases/ref/SIG/...`).
3. The same notices are under the bells of M. Tutu and of Chloé.

To read the page, open an SSH tunnel from your own computer and browse it locally:

```bash
ssh -L 8025:127.0.0.1:8025 <user>@<demo-server>
# then http://localhost:8025
```

### 5. Show it publicly (optional)

To let an audience watch the e-mails arrive, publish the page behind nginx **with a password**,
under a path of the demo's site. Add `--webroot mailpit` to `ExecStart` (the page then answers
under `/mailpit/`), create the password file and the location:

```bash
apt install apache2-utils                       # for htpasswd
htpasswd -c /etc/nginx/mailpit.htpasswd demo    # asks for the password
```

```nginx
# in the server block of the demo, beside location /
location /mailpit/ {
    auth_basic           "Mailpit";
    auth_basic_user_file /etc/nginx/mailpit.htpasswd;
    proxy_pass           http://127.0.0.1:8025;
    proxy_http_version   1.1;
    proxy_set_header     Upgrade $http_upgrade;    # the page updates over a websocket
    proxy_set_header     Connection "upgrade";
}
```

Whoever has the password can read and delete the caught e-mails; they hold nothing but invented
data.

### Daily use, upgrade, removal

- **The nightly reset** erases the demo, not Mailpit: old e-mails stay until the newest 2,000
  push them out. To empty it with the demo, add to `goeland-demo-reset.service` the line
  `ExecStartPost=/usr/bin/curl -fsS -X DELETE http://127.0.0.1:8025/api/v1/messages` (prefix
  the path with `/mailpit` when `--webroot mailpit` is set).
- **Upgrade:** repeat step 1 with the new version, then `systemctl restart mailpit`.
- **Turn the e-mails off:** empty `GOELAND_SMTP_HOST` and restart `goeland`; the notifications
  stay in the application. Remove Mailpit with `systemctl disable --now mailpit`, then delete
  `/etc/systemd/system/mailpit.service`, `/usr/local/bin/mailpit`, `/var/lib/mailpit` and the
  user.
- **An e-mail did not arrive:** the person has no e-mail address, or turned that kind of notice
  off in their notification preferences (the bell, « Préférences de notification »); a notice
  written while `GOELAND_SMTP_HOST` was empty is never mailed afterwards. When the relay refuses
  (Mailpit stopped, wrong port) the server retries with growing delays for about six hours, then
  gives up: the e-mail appears in Administration › E-mails en échec with the relay's error. The
  server refuses to start when `GOELAND_SMTP_HOST` is not a loopback host in demo mode, or when
  `GOELAND_PUBLIC_URL` is missing.
- Only changes made less than an hour ago are notified: the demo's generated history sends
  nothing.

### Mail sender apart (optional, GLD-112)

The demo needs none of this: Mailpit asks for no password, a single process is simpler. With a
real relay and its credentials, let **`goeland-notify`** mail instead of the server: a separate
binary (no SPA, no API) that makes one pass — send the due mails, purge the old notifications —
and exits. The server keeps writing the notifications, so the bell stays immediate; only the
mails wait for the next pass. Every state of a mail (attempts, next attempt, lease) lives in the
database: any interval works, and two passes that overlap never send a mail twice.

**1. Install the binary**, from the same release as the server (they must stay at one version):

```bash
VERSION=v0.35.0   # the server's release (goeland-notify ships from v0.34.0)
curl -fLO "https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/releases/download/${VERSION}/goeland-notify-linux-amd64.tar.gz"
curl -fLO "https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/releases/download/${VERSION}/SHA256.txt"
sha256sum -c --ignore-missing SHA256.txt          # must print: goeland-notify-linux-amd64.tar.gz: OK
tar -xzf goeland-notify-linux-amd64.tar.gz
install -o root -g root -m 755 goeland-notify-linux-amd64 /usr/local/bin/
goeland-notify-linux-amd64 -version
```

**2. Move the relay's settings out of the server's file:**

```bash
install -o root -g root -m 600 /dev/null /etc/goeland/notify.env
cat > /etc/goeland/notify.env <<'EOF'
GOELAND_SMTP_HOST=<relay-host>
GOELAND_SMTP_PORT=587
GOELAND_SMTP_USER=<smtp-user>
GOELAND_SMTP_PASSWORD=<smtp-password>
GOELAND_SMTP_FROM=Goeland <noreply@example.org>
EOF
# In /etc/goeland/config.env: delete every GOELAND_SMTP_* line, then add
#   GOELAND_NOTIFY_SENDER=worker
systemctl restart goeland   # it refuses to start while a GOELAND_SMTP_* is left in config.env
```

**3a. Run it with the systemd timer** (recommended: journald logs, a fresh user per pass, a
failed pass visible in `systemctl --failed`):

```bash
install -o root -g root -m 644 goeland-notify.service goeland-notify.timer /etc/systemd/system/   # from this directory
systemctl daemon-reload
systemctl enable --now goeland-notify.timer     # a pass every 2 minutes (OnUnitActiveSec)
systemctl start goeland-notify                  # one pass now
journalctl -u goeland-notify -n 5               # « goeland-notify pass » sent=… failed=…
```

The service runs under `DynamicUser=yes`: the server, user `goeland`, cannot read its
environment, where the password is. To keep the network to the database and the relay only,
uncomment `IPAddressDeny=any` / `IPAddressAllow=localhost <relay-ip>` in the service, and give
the server `IPAddressDeny=<relay-ip>` in a drop-in (`systemctl edit goeland`).

**3b. Or with cron**, under a user of its own, from a file in shell syntax (quote the values: a
shell reads it, not systemd):

```bash
useradd --system --no-create-home --shell /usr/sbin/nologin goeland-notify
install -o goeland-notify -g goeland-notify -m 600 /dev/null /etc/goeland/notify-cron.env
# /etc/goeland/notify-cron.env: the database settings of config.env (DB_HOST, DB_PORT, DB_NAME,
# DB_USER, DB_PASSWORD, DB_SSL_MODE), GOELAND_AUTH_MODE, GOELAND_PUBLIC_URL, GOELAND_NOTIFY_LANG
# and the GOELAND_SMTP_* above, one per line, e.g. GOELAND_SMTP_FROM='Goeland <noreply@example.org>'
cat > /etc/cron.d/goeland-notify <<'EOF'
*/2 * * * * goeland-notify set -a; . /etc/goeland/notify-cron.env; /usr/local/bin/goeland-notify-linux-amd64 2>&1 | logger -t goeland-notify
EOF
```

**Watch that it runs.** No daemon means nobody notices a stopped cron: the bell keeps working
while the mails pile up. The server's metrics show it (`GOELAND_METRICS_ADDRESS`):
`goeland_notification_mail_oldest_due_age_seconds` keeps growing when no pass runs (alert above
15 minutes, say), `goeland_notification_mails{state="pending"|"failed"}` counts the queue. A pass
exits with status 1 on a configuration or database error, 2 when the relay refused every mail;
the given-up mails are in Administration › E-mails en échec.

**To go back** to the server mailing itself: move the lines of `notify.env` into `config.env`,
remove `GOELAND_NOTIFY_SENDER`, `systemctl disable --now goeland-notify.timer` (or delete
`/etc/cron.d/goeland-notify`), and `systemctl restart goeland`.

## Daily use, upgrade, removal

- **The nightly reset** erases the demo, not Mailpit: old e-mails stay until the newest 2,000
  push them out. To empty it with the demo, add to `goeland-demo-reset.service` the line
  `ExecStartPost=/usr/bin/curl -fsS -X DELETE http://127.0.0.1:8025/api/v1/messages` (prefix
  the path with `/mailpit` when `--webroot mailpit` is set).
- **Upgrade:** repeat step 1 with the new version, then `systemctl restart mailpit`.
- **Turn the e-mails off:** empty `GOELAND_SMTP_HOST` and restart `goeland`; the notifications
  stay in the application. Remove Mailpit with `systemctl disable --now mailpit`, then delete
  `/etc/systemd/system/mailpit.service`, `/usr/local/bin/mailpit`, `/var/lib/mailpit` and the
  user.
- **An e-mail did not arrive:** the person has no e-mail address, or turned that kind of notice
  off in their notification preferences (the bell, « Préférences de notification »); a notice
  written while `GOELAND_SMTP_HOST` was empty is never mailed afterwards. When the relay refuses
  (Mailpit stopped, wrong port) the server retries with growing delays for about six hours, then
  gives up: the e-mail appears in Administration › E-mails en échec with the relay's error. The
  server refuses to start when `GOELAND_SMTP_HOST` is not a loopback host in demo mode, or when
  `GOELAND_PUBLIC_URL` is missing.
- Only changes made less than an hour ago are notified: the demo's generated history sends
  nothing.

### Mail sender apart (optional, GLD-112)

The demo needs none of this: Mailpit asks for no password. With a real relay and its
credentials, let a separate service mail, so that the server never holds them:

```bash
# The relay's settings, moved out of config.env into a file only the sender reads.
install -o root -g root -m 600 /dev/null /etc/goeland/notify.env
cat > /etc/goeland/notify.env <<'EOF'
GOELAND_SMTP_HOST=<relay-host>
GOELAND_SMTP_PORT=587
GOELAND_SMTP_USER=<smtp-user>
GOELAND_SMTP_PASSWORD=<smtp-password>
GOELAND_SMTP_FROM=Goeland <noreply@example.org>
EOF
# In /etc/goeland/config.env: delete every GOELAND_SMTP_* line, then add
#   GOELAND_NOTIFY_SENDER=worker
install -o root -g root -m 644 goeland-notify.service /etc/systemd/system/   # from this directory
systemctl daemon-reload
systemctl restart goeland
systemctl enable --now goeland-notify
journalctl -u goeland-notify -n 20      # « notify-worker listening », no configuration error
```

The server refuses to start while a `GOELAND_SMTP_*` is left in `config.env`; the sender reads
`config.env` too (database, `GOELAND_PUBLIC_URL`, `GOELAND_NOTIFY_LANG`) and answers
`/health` on `127.0.0.1:8090` (`GOELAND_NOTIFY_WORKER_ADDRESS`). To go back, move the lines into
`config.env` again, remove `GOELAND_NOTIFY_SENDER`, and `systemctl disable --now goeland-notify`.

## Daily use

```bash
systemctl start goeland-demo-reset           # regenerate the demo now (the "-r")
systemctl enable --now goeland-demo-reset.timer  # ... or every night at 03:30
systemctl status goeland                     # the server
journalctl -u goeland -f                     # its logs
```

Regenerate the demo the day before showing it at the latest: its work in progress (DEMO_SCRIPT
§4.8 to §4.12) is dated from the generation day, so the deadlines (« en retard », « aujourd'hui »)
stay true; a nightly timer also wipes what visitors changed.

**Amount of data:** `GOELAND_DEMO_PROFILE` in `seed.env` is `demo` (the stories and their
background of about 400 cases, [DEMO_SCRIPT.md §5](../../docs/DEMO_SCRIPT.md), a few minutes) or
`small` (the stories only, a few seconds); a `seed.env` without it generates `small`.

**Language of the demo:** set `GOELAND_DEMO_LANG` to `fr` (default), `en` or `de` in `seed.env`,
then run the reset; the interface opens in that language. To serve several languages, give each
one its own database and document path.

## Upgrade to a new release

1. Read the release's section of [CHANGELOG.md](../../CHANGELOG.md), above all its « Upgrading »
   notes.
2. Update this directory (`git pull` in the clone, or the files of the new tag): the units, the
   samples and `install.sh` may have changed with the release.
3. Download and check the new binary as in [Install](#install).
4. Compare your settings with the samples: `install.sh` keeps existing env files, so a variable a
   release added is not in them yet (`GOELAND_DEMO_PROFILE` came with v0.26.0; a missing one takes
   its default):

   ```bash
   diff <(sed -n 's/=.*//p' seed.env.sample | sort) <(sudo sed -n 's/=.*//p' /etc/goeland/seed.env | sort)
   diff <(sed -n 's/=.*//p' config.env.sample | sort) <(sudo sed -n 's/=.*//p' /etc/goeland/config.env | sort)
   ```

5. Install and regenerate: `sudo ./install.sh -b goeland-server-linux-amd64`. It replaces the
   binary, refreshes the units and runs the reset, which applies the new migrations as the schema
   owner (the server in `verify` mode refuses to start while one is pending) and regenerates the
   demo with the stories of the new version.
6. Check the version served: `curl -s 127.0.0.1:8080/goAppInfo`.

A demo is always regenerated, never migrated in place: what visitors changed is not kept.

## Uninstall

```bash
systemctl disable --now goeland.service goeland-demo-reset.timer
rm /etc/systemd/system/goeland{.service,-demo-reset.service,-demo-reset.timer} /usr/local/sbin/goeland-demo-recreate-db
systemctl daemon-reload
runuser -u postgres -- dropdb goeland_demo
runuser -u postgres -- psql -c 'DROP ROLE goeland_app;' -c 'DROP ROLE goeland_owner;'
rm -rf /etc/goeland /var/lib/goeland /usr/local/bin/goeland-server-linux-amd64
userdel goeland
```

## Simpler variant: one role

For a throw-away demo server, one role may own the schema and run the server: put `goeland_owner`
in both env files, set `GOELAND_DB_MIGRATE=auto` in `config.env`, leave `GOELAND_DB_APP_ROLE`
empty, and remove the `ExecStartPost=` line of `goeland-demo-reset.service`. The server then
migrates at startup; the two-role setup above is the one production uses.

## Troubleshooting

- **The server logs « database not reachable yet, retrying »:** the database does not exist yet, or
  `DATABASE_URL` is set in `config.env` (it wins over `DB_*`: leave it empty). Run the reset.
- **The server refuses to start in demo mode:** the database was not generated by `demo-seed`
  (no `demo_dataset` row). Run the reset.
- **« must connect as the schema owner »:** `seed.env` names the runtime role; it must name
  `goeland_owner`, the owner of the database `goeland-demo-recreate-db` created.
- **« ... has no demo marker: refusing to drop it »:** `DB_NAME` names a database `demo-seed` did
  not generate (perhaps a real one). The reset never drops it; drop it yourself if it is disposable.
- **Password prompts from `psql`:** the root step uses the `postgres` OS user over the socket; if
  `pg_hba.conf` does not allow `peer` for `local` connections of `postgres`, restore that line.
- **Uploads fail with « 413 Request Entity Too Large »:** the reverse proxy limits the request size
  (`client_max_body_size` with nginx, see [Reverse proxy](#reverse-proxy)).
- **The reset is slow:** profile `demo` writes some 8,000 requests (about two minutes on a laptop);
  `TimeoutStartSec=15min` in `goeland-demo-reset.service` leaves room for a small server.

## See also

- [docs/DEMO_SCRIPT.md](../../docs/DEMO_SCRIPT.md): the demo users, the stories to show (§6 gives an
  order) and the background.
- [.env_sample](../../.env_sample): every variable the server reads, with its default.
- [docs/PRODUCTION_READINESS.md](../../docs/PRODUCTION_READINESS.md): what a real deployment needs
  beyond this demo (authentication, backups, object storage, ...).
- [deployments/k8s/README.md](../k8s/README.md): the same server on Kubernetes.
- [scripts/demo_seed.sh](../../scripts/demo_seed.sh): the demo on a development machine, from the
  sources.

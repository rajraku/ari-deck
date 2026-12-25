# AriDeck

A web console for Asterisk over ARI: run conferences, see which phones are online, browse sounds and watch every event live, from your browser.

> **Status: early scaffold (phase 0).** The service builds, connects to ARI and streams events to a basic console. You can set the Asterisk server, list phones and sounds (with a built-in or custom filter), create and end conferences, play sounds into them and watch events. The Events panel also shows the ari-go calls and ARI requests behind each action. Sign-in and roles are not built yet.

AriDeck is one Go program. It holds a single connection to the Asterisk REST Interface (ARI) and serves a React web app with the UI baked in, so a release is one file plus a config file. The browser only ever talks to AriDeck; Asterisk's credentials stay on the server.

```
browser ──HTTPS + one WebSocket──▶ arideck ──ARI REST + events──▶ Asterisk 24
```

## Roadmap

AriDeck grows one group of ARI resources per release, from v0.1 (conferences, phones, sounds and a live event console) to every ARI operation at v1.0. See [ROADMAP.md](ROADMAP.md) for the phases.

## Quick start

AriDeck needs one setting to start: the first admin's password. Everything else has a default, and the Asterisk server is set on the Settings screen after you sign in.

```sh
cp .env.example .env    # set ARIDECK_ADMIN_PASSWORD
```

Then run it either way:

- **Docker:** `docker compose -f deploy/docker-compose.yml up --build` (or `make up`). For an Asterisk on the same machine, its address is `http://host.docker.internal:8088/ari`.
- **Binary:** `make all && ./bin/arideck` (needs Go 1.26+ and Node 22+), or download a release.

Open http://localhost:8080. Until a server is set, AriDeck runs unconnected and says so at the top of the page.

> **Today (phase 0):** the screens work, but sign-in arrives in v0.1. Until then, anyone who can open AriDeck can change the server and run conferences, so keep it on localhost.

### No Asterisk yet? Optional test server

[`deploy/asterisk`](deploy/asterisk) has an Asterisk 24 test server with ARI, two SIP phones (1001, 1002) and a conference extension (8000) set up. It is optional, runs as its own service, and keeps its passwords in `deploy/.env`. The first build compiles Asterisk from source, which takes a while.

```sh
cp deploy/.env.example deploy/.env    # the test server's passwords

# Test server on its own (ARI on http://localhost:8088/ari)
docker compose -f deploy/asterisk/docker-compose.yml up -d --build

# Or AriDeck and the test server together; AriDeck is pointed at it for you
docker compose -f deploy/docker-compose.with-asterisk.yml up --build
```

`make pbx-up` and `make dev-up` run the same two setups.

With Podman, [`deploy/podman-compose.with-asterisk.yml`](deploy/podman-compose.with-asterisk.yml) runs both together. It also works from a Windows checkout and adds test phones 2001-2100. It doesn't point AriDeck at the test server: on the Settings screen, use `http://asterisk:8088/ari`, user `arideck` and `ARI_PASSWORD` from `deploy/.env`.

```sh
podman compose -f deploy/podman-compose.with-asterisk.yml up --build -d
```

## Settings

Settings come from, highest priority first: environment variables (`ARIDECK_*`), the `.env` file, an optional YAML config file (`-config arideck.yaml`, see [`arideck.example.yaml`](arideck.example.yaml)), and built-in defaults. Passwords and the secret key are only read from the environment or from a file path, never from the YAML, so the YAML can live in Git.

- **Asterisk server:** set on the Settings screen. AriDeck tests the connection, then saves it with the ARI password encrypted (in `settings.json` in the data folder for now, in the database once that arrives) and reconnects without a restart. A server in the config file or environment takes priority.
- **Data folder:** `data/` in the folder AriDeck runs from (`/data` in Docker) holds the saved settings, the database (from v0.1) and `secret.key`, the key that encrypts saved passwords. AriDeck creates the key on first start unless `ARIDECK_SECRET_KEY` is set. Back up the whole folder: without the key, saved passwords have to be entered again.
- **Network:** AriDeck listens on `127.0.0.1:8080` by default. To reach it from other machines, set up TLS (`tls.cert_file` and `tls.key_file`) or put it behind a reverse proxy and set `tls.behind_proxy: true`.

### Sign-in

On first start AriDeck creates one admin, named `admin` unless `ARIDECK_ADMIN_USER` says otherwise, with the password from `ARIDECK_ADMIN_PASSWORD`, and asks for a new password at first sign-in. After that the `.env` value is ignored, and every other user is managed in the web UI. Set `users.enabled: false` in the config file to keep that admin as the only account. There are no password rules: AriDeck runs on your own network and the choice is yours. If the admin password is empty, AriDeck still starts and logs how to add one. *(Sign-in arrives in v0.1; today the scaffold only reads these settings.)*

## Asterisk side

Three files to touch (working examples in [`deploy/asterisk/conf`](deploy/asterisk/conf)):

**`http.conf`**: ARI needs Asterisk's HTTP server, which is off by default.

```ini
[general]
enabled = yes
bindaddr = 127.0.0.1
bindport = 8088
```

**`ari.conf`**: the user AriDeck signs in as.

```ini
[general]
enabled = yes

[arideck]
type = user
read_only = no
password = <your ARI password>
```

**`extensions.conf`**: how calls reach AriDeck. ARI can only put a call into a conference when the call is inside AriDeck's Stasis app. There are two ways in:

- **AriDeck calls the phone.** Nothing to configure: choose **Invite phones** in a conference, and each phone that answers joins it.
- **The phone dials in.** Send a number to the app; the arguments name the conference, which AriDeck creates if it isn't running yet:

```ini
exten => 8000,1,Answer()
 same => n,Stasis(arideck,conf,sales)
 same => n,Hangup()
```

**Your own sounds:** put them in `/var/lib/asterisk/sounds/custom/`, or in a language folder such as `/var/lib/asterisk/sounds/en/custom/`. They show on the Sounds screen as `custom/<name>`, can be played into conferences, and are tinted under the **Custom** filter. A sound with no description in Asterisk's sound index also counts as custom.

## Security

AriDeck controls your phone system: anyone who can use it can hang up calls, and later phases add listening in and recording. Keep it on a private network or behind TLS, use AriDeck's own roles, and keep ARI on localhost or TLS too. Many places require callers to be told when a call is recorded or monitored; the supervisor role is off for new users for that reason.

Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).

## Project layout

```
cmd/arideck/        main: commands (serve, doctor, version), flags
internal/config/    .env + YAML + ARIDECK_* loading and validation
internal/secret/    the key that encrypts saved passwords
internal/ari/       the one ARI connection: connect, reconnect, forward events, make calls
internal/trace/     puts AriDeck's own calls in the event feed
internal/events/    event hub: number, buffer, filter, fan out to browsers
internal/state/     live model of bridges, channels and endpoints
internal/service/   use cases such as "create a conference"
internal/api/       HTTP API, event WebSocket, embedded UI
internal/auth/      users, roles, bootstrap admin, origin checks
internal/store/     SQLite: users, audit log, event history
internal/ami/       optional AMI client (later phase)
web/                React + TypeScript + Vite; build is embedded in the binary
deploy/             Docker and Podman setups for AriDeck; deploy/asterisk is the optional Asterisk 24 test server
test/integration/   tests against a real Asterisk
```

The rule that keeps it clean: `api` calls `service`, `service` calls `ari` and `state`, and nothing calls upward.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Small ARI resources such as mailboxes and device states make good first issues.

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE). AriDeck works with Asterisk but is not part of the Asterisk project; Asterisk is a trademark of Sangoma Technologies.

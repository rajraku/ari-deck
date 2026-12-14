# AriDeck

A web console for Asterisk over ARI: run conferences, see which phones are online, browse sounds and watch every event live, from your browser.

> **Status: early scaffold (phase 0).** The service builds, connects to ARI and streams events to a basic console. The v0.1 features below are not built yet.

AriDeck is one Go program. It holds a single connection to the Asterisk REST Interface (ARI) and serves a React web app with the UI baked in, so a release is one file plus a config file. The browser only ever talks to AriDeck; Asterisk's credentials stay on the server.

```
browser ──HTTPS + one WebSocket──▶ arideck ──ARI REST + events──▶ Asterisk 24
```

## Roadmap

Each phase ends with a tagged release. The goal is every ARI operation (about 109 across 11 resources) reachable from the site by v1.0.

| Phase | Release | What it adds | ARI resources |
|---|---|---|---|
| 0 | scaffold | Go service, React app, event hub, CI, dev stack | — |
| 1 | v0.1 | Create and end conferences, list phones, list sounds, live event console, sign-in and roles | Bridges, Endpoints, Sounds, Events |
| 2 | v0.2 | Call control: originate, answer, hang up, hold, mute, DTMF, transfer | Channels, Bridges |
| 3 | v0.3 | Play sounds and music on hold, record calls and rooms, sound preview | Playbacks, Recordings, Bridges |
| 4 | v0.4 | Presence lights, message-waiting counts, SIP messages and REFER, user events | Device states, Mailboxes, Endpoints, Events |
| 5 | v0.5 | Admin screens: modules, logging, global variables, config objects; single sign-on | Applications, Asterisk |
| 6 | v1.0 | Listen in and whisper, external media, call quality stats, outbound WebSockets | Channels |

Features that only exist in AMI (ConfBridge() rooms, phone IP addresses, queues, parking) come later through an optional AMI module that is off by default.

## Quick start (Docker, about five minutes)

Needs Docker with Compose.

```sh
cp deploy/.env.example deploy/.env    # then set the passwords in deploy/.env
docker compose -f deploy/docker-compose.yml up --build
```

Open http://localhost:8080. The stack builds Asterisk 24 from source the first time, which takes a while.

## Running against your own Asterisk

1. Build: `make all` (needs Go 1.26+ and Node 22+), or download a release.
2. Copy `.env.example` to `.env` and fill in the ARI URL, ARI password and the first admin's password.
3. Run `./bin/arideck doctor` to check the ARI connection, then `./bin/arideck`.

AriDeck listens on `127.0.0.1:8080` by default. To reach it from other machines, set up TLS (`tls.cert_file` and `tls.key_file`) or put it behind a reverse proxy and set `tls.behind_proxy: true`.

### Sign-in

On first start AriDeck creates one admin from `ARIDECK_ADMIN_USER` and `ARIDECK_ADMIN_PASSWORD` (normally in `.env`) and asks for a new password at first sign-in. After that the `.env` values are ignored, and every other user is managed in the web UI. Set `ARIDECK_USERS_ENABLED=false` to keep that admin as the only account. There are no password rules: AriDeck runs on your own network and the choice is yours. If the admin password is empty, AriDeck still starts and logs how to add one. *(Sign-in arrives in v0.1; today the scaffold only reads these settings.)*

### Settings

Settings come from, highest priority first: environment variables (`ARIDECK_*`), a `.env` file in the working directory, and an optional YAML file (`-config arideck.yaml`, see [`arideck.example.yaml`](arideck.example.yaml)). Passwords are only read from the environment or from a file path, never from the YAML, so the YAML can live in Git.

### Asterisk side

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

- **AriDeck calls the phone.** Nothing to configure: AriDeck originates the call into its own app.
- **The phone dials in.** Send a number to the app; the arguments name the conference:

```ini
exten => 8000,1,Answer()
 same => n,Stasis(arideck,conf,sales)
 same => n,Hangup()
```

## Security

AriDeck controls your phone system: anyone who can use it can hang up calls, and later phases add listening in and recording. Keep it on a private network or behind TLS, use AriDeck's own roles, and keep ARI on localhost or TLS too. Many places require callers to be told when a call is recorded or monitored; the supervisor role is off for new users for that reason.

Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).

## Project layout

```
cmd/arideck/        main: commands (serve, doctor, version), flags
internal/config/    .env + YAML + ARIDECK_* loading and validation
internal/ari/       the one ARI connection: connect, reconnect, forward events, call tracing
internal/events/    event hub: number, buffer, filter, fan out to browsers
internal/state/     live model of bridges, channels and endpoints
internal/service/   use cases such as "create a conference"
internal/api/       HTTP API, event WebSocket, embedded UI
internal/auth/      users, roles, bootstrap admin, origin checks
internal/store/     SQLite: users, audit log, event history
internal/ami/       optional AMI client (later phase)
web/                React + TypeScript + Vite; build is embedded in the binary
deploy/             Docker dev stack with Asterisk 24
test/integration/   tests against a real Asterisk
```

The rule that keeps it clean: `api` calls `service`, `service` calls `ari` and `state`, and nothing calls upward.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Small ARI resources such as mailboxes and device states make good first issues.

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE). AriDeck works with Asterisk but is not part of the Asterisk project; Asterisk is a trademark of Sangoma Technologies.

# AriDeck roadmap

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

Each phase also raises the ARI coverage number, adds integration tests and updates the feature table in the [README](README.md). Phases 4 and 5 may swap if users ask for admin screens sooner.

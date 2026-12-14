# Security policy

AriDeck controls a phone system, so security reports are welcome and taken seriously.

## Reporting a vulnerability

Please report privately through GitHub's **Report a vulnerability** button on the Security tab of this repository. Don't open a public issue.

Include what you found, how to reproduce it, and the AriDeck and Asterisk versions. We aim to reply within 7 days and to agree a disclosure date with you.

## Supported versions

Before 1.0, only the latest release gets security fixes.

## Deployment advice

- AriDeck listens on 127.0.0.1 by default. Expose it only over TLS or behind a reverse proxy that terminates TLS.
- Keep the ARI HTTP server on localhost or TLS, and use a dedicated ARI user.
- Never commit `.env`; it holds the ARI and admin passwords.

#!/bin/sh
# Renders the AriDeck dev configs with passwords from the environment, so no
# password is ever committed. Fails fast if one is missing.
set -eu
: "${ARI_PASSWORD:?set ARI_PASSWORD (see deploy/.env.example)}"
: "${ARI_RO_PASSWORD:?set ARI_RO_PASSWORD (see deploy/.env.example)}"
: "${SIP_PASSWORD:?set SIP_PASSWORD (see deploy/.env.example)}"
export ARI_PASSWORD ARI_RO_PASSWORD SIP_PASSWORD
for f in /etc/asterisk/templates/*.conf; do
    envsubst '$ARI_PASSWORD $ARI_RO_PASSWORD $SIP_PASSWORD' < "$f" > "/etc/asterisk/$(basename "$f")"
done
exec "$@"

#!/bin/sh
set -e
mkdir -p /var/lib/tor/pokerdrone
chown -R tor:tor /var/lib/tor
chmod 700 /var/lib/tor/pokerdrone
# tor started as root switches to the 'tor' user (User directive in torrc).
exec tor -f /etc/tor/torrc

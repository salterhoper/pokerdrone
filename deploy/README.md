# Deploying PokerDrone over Tor

This directory deploys the backend as a **Tor hidden service**. All app↔server
traffic flows through Tor, so a network observer (e.g. an ISP) sees only Tor
traffic — never the backend address or the activity.

## Design

- `postgres`, `server` and `tor` run as one isolated Compose project
  (`name: pokerdrone`) on a dedicated bridge network and dedicated volumes.
- **No host ports are published.** The only way in is the Tor hidden service,
  so the stack can share a host with other services without colliding.
- `tor` publishes a v3 onion that forwards `:80` → `server:8787`. The onion key
  is persisted in the `pokerdrone_tor` volume, so the `.onion` address is stable
  across restarts.

## Deploy

```sh
git clone https://github.com/salterhoper/pokerdrone.git
cd pokerdrone
cp deploy/env.example deploy/.env
# edit deploy/.env: set strong POSTGRES_PASSWORD and PA_JWT_SECRET
docker compose -f deploy/compose.medusa.yml --env-file deploy/.env up -d --build
```

Get the generated `.onion` address:

```sh
docker exec pokerdrone-tor cat /var/lib/tor/pokerdrone/hostname
```

## Connect the app

1. Install **Orbot** on the device and start it (SOCKS proxy at `127.0.0.1:9050`).
2. In PokerDrone → **Settings → Privacy — Tor routing**, keep Tor on (default).
3. On the **Connect** screen, enter `http://<your-onion-address>.onion`.

The app routes OkHttp (REST + SSE) through the SOCKS proxy; `.onion` names are
resolved remotely over Tor, so no DNS leaks to the local network.

## Verify end-to-end

```sh
docker run --rm alpine:3.20 sh -c '
  apk add --no-cache tor curl >/dev/null
  tor --SocksPort 9050 --DataDirectory /tmp/t >/tmp/t.log 2>&1 &
  until grep -q "Bootstrapped 100" /tmp/t.log; do sleep 2; done
  curl -s --socks5-hostname 127.0.0.1:9050 http://<onion>.onion/api/health'
# → {"setup_complete":false,"status":"ok"}
```

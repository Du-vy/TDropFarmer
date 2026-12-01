# TDropFarmer 🎁💰

TDropFarmer is a lightweight, clean-room Twitch Drops and Channel Points farmer bot written in Go. It operates efficiently in the background, automatically monitoring active drop campaigns, switching streams to maximize progress, and claiming channel points and drop rewards.

Designed for performance and safety, it runs as a native CLI binary or within a minimal Docker container.

---

## Features

- **Automated Drops Farming**: Dynamically tracks active campaigns, watches the most relevant live streams, and advances progress.
- **Channel Points Claiming**: Automatically claims periodic channel point bonuses (bonuses, click-to-claims) for watched streams.
- **Priority-Based Farming**: Configure a custom list of games to prioritize. If no campaigns are available for those games, it falls back to others.
- **Twitch Login**: Imports Twitch's Android app token, the only client Twitch currently allows to read the drop campaign directory.
- **Discord & Webhook Notifications**: Receive notifications on Discord or custom endpoints when drops are claimed or progress updates.
- **Clean Logging**: Beautifully formatted terminal logs with exact drop percentages, points updates, and streamer status.
- **Ultra-lightweight Docker Image**: Built on top of Alpine Linux (minimal footprint, low resource consumption).

> **Game account linking:** TDropFarmer only farms campaigns whose game account is
> linked to Twitch. Twitch still counts watch time for unlinked campaigns, but the
> claim stays pending (`isUserAccountConnected=false`) until the account is linked,
> so farming them would not produce a deliverable reward. Completed drops from an
> unlinked game are left claimable and are retried after the account is linked.

---

## Quick Start (with Docker & Docker Compose)

The easiest way to run TDropFarmer is via Docker Compose.

### Prerequisites
- [Docker](https://docs.docker.com/get-docker/)
- [Docker Compose](https://docs.docker.com/compose/install/)

### Setup

1. Copy the example configuration file:
   ```sh
   cp config.example.json config.json
   ```
2. Edit `config.json` and configure your Twitch username:
   ```json
   "account": {
     "username": "your_twitch_username"
   }
   ```
3. Generate the token on your PC/host, not on the VPS. From a local build:
   ```sh
   ./tdropfarmer login --config ./config.json
   ```
   Or, if you prefer using Docker on your PC:
   ```sh
   docker compose run --rm -it tdropfarmer login --config /app/config.json
   ```
   Open the printed URL while signed in to Twitch. After Twitch redirects, copy the full address
   (it contains `#access_token=...`) and paste it into the terminal. This writes `data/token.json`.
4. Copy the generated token to the server:
   ```sh
   scp data/token.json user@vps:/path/to/TDropFarmer/data/token.json
   ```
   With Portainer, upload `token.json` to the stack's `./data` folder or to the container's
   `/app/data` volume. You do not need to send input to the container.
5. Start the application:
   ```sh
   docker compose up -d
   ```

---

## Installation & Running (Local Go Binary)

If you prefer to run TDropFarmer locally:

### Build from Source
Ensure you have **Go 1.26+** installed.

```sh
# Clone the repository
git clone https://github.com/Du-vy/TDropFarmer.git
cd TDropFarmer

# Build the binary
go build -o tdropfarmer ./cmd/tdropfarmer
```

### Commands

* **Log in / import a token**:
  ```sh
  ./tdropfarmer login --config ./config.json
  ```
* **Run the bot**:
  ```sh
  ./tdropfarmer run --config ./config.json
  ```
* **Verify configuration**:
  ```sh
  ./tdropfarmer validate --config ./config.json
  ```
* **Print version**:
  ```sh
  ./tdropfarmer version
  ```

---

## Login

Since September 2026 Twitch only returns the drop campaign directory to its Android app
client (`kd1unb4b3q4t58fwlpcbzcbnm76a8fp`). Device-flow tokens from the TV or web clients
receive an empty campaign list, so the farmer uses the Android app token exclusively.

The Android client used to support device-code login (`twitch.tv/activate`), but Twitch
disabled that grant for this client around October 2026; `oauth2/device` now returns
`invalid client`. The TV client still supports device-code but cannot read campaigns, so
the Android token has to be imported through the implicit grant below.

The recommended flow is to generate the token on your PC/host and copy the resulting
`data/token.json` to the server. This avoids interactive input inside Docker or Portainer.

1. On your PC/host, run:
   ```sh
   ./tdropfarmer login --config ./config.json
   ```
   Or, using Docker on your PC:
   ```sh
   docker compose run --rm -it tdropfarmer login --config /app/config.json
   ```
2. Open the printed URL while signed in to Twitch. After Twitch redirects, copy the full
   address (it contains `#access_token=...`) and paste it into the terminal. If the address
   bar no longer shows it, copy it from your browser history.
3. Copy the generated `data/token.json` to the server:
   ```sh
   scp data/token.json user@vps:/path/to/TDropFarmer/data/token.json
   ```
   With Portainer, upload `token.json` to the stack's `./data` directory or to the
   container's `/app/data` volume.

Non-interactive alternative:

```sh
./tdropfarmer login --config ./config.json --token 'https://www.twitch.tv/#access_token=...&scope=&token_type=bearer'
```

If `run` starts without a token, it prints these instructions and exits, so the container
logs show what to do. No input is needed inside the container.

The token is stored in `data/token.json`. It grants broad access to the Twitch account, so
keep that file private. To revoke it, send the token to
`https://id.twitch.tv/oauth2/revoke` with `client_id=kd1unb4b3q4t58fwlpcbzcbnm76a8fp`, or
change your Twitch password.

---

## Configuration Guide (`config.json`)

Here is an overview of the key configuration fields:

| Field | Type | Description |
| :--- | :--- | :--- |
| `account.username` | String | Your Twitch login username. |
| `watch.priority_games` | Array | List of games to prioritize (e.g. `["World of Tanks: HEAT", "Corepunk"]`). Matches Twitch categories exactly. |
| `watch.fallback_all_campaigns` | Boolean | If `true`, the bot will farm any available drop campaigns if none of your priority games are live. |
| `watch.auto_start_campaigns` | Boolean | Automatically start available campaigns if not already in progress. |
| `watch.tick_seconds` | Integer | Interval in seconds between engine evaluation loops (default: `20`). |
| `features.claim_bonuses` | Boolean | Enable automated channel points bonus claims. |
| `features.claim_drops` | Boolean | Enable automated drop reward claiming. |
| `features.dry_run` | Boolean | If `true`, simulates claiming rewards without performing the actual claim requests. |
| `storage.path` | String | Path to store local data, authorization tokens, and caches (default: `./data`). |
| `logging.level` | String | Logging level (`debug`, `info`, `warn`, `error`). |
| `notifications` | Object | Discord / Custom Webhook integration settings. |
| `network.proxy_url` | String | Optional SOCKS5 proxy for all Twitch traffic (e.g. `socks5://warp:1080`). Empty (default) means direct connection. |

---

## Optional: Route Traffic Through Cloudflare WARP (Docker)

TDropFarmer can route **all** its Twitch traffic (GraphQL, Helix, auth, watch telemetry, and IRC chat) through a SOCKS5 proxy. This is entirely opt-in: without it, the bot connects directly exactly as before.

The bundled [docker-compose.warp.yml](docker-compose.warp.yml) overlay adds a [Cloudflare WARP](https://github.com/cmj2002/warp-docker) sidecar container that exposes a SOCKS5 proxy at `warp:1080`. To enable it:

1. Point the bot at the sidecar in `config.json`:
   ```json
   "network": {
     "proxy_url": "socks5://warp:1080"
   }
   ```
2. Start with the overlay layered on top of the base compose file:
   ```sh
   docker compose -f docker-compose.yml -f docker-compose.warp.yml up -d
   ```

The bot waits for the WARP tunnel to become healthy before starting. Keep both steps in sync: the `proxy_url` makes the bot use the tunnel, the overlay provides it.

Outside Docker, `network.proxy_url` accepts any SOCKS5 proxy, e.g. `socks5://127.0.0.1:1080`.

Notes:
- Only `socks5://` / `socks5h://` proxies are supported. An HTTP proxy could not tunnel the IRC chat connection, which would leave your account connecting from two different IPs at once.
- Discord/webhook notifications are intentionally **not** proxied; only Twitch-bound traffic goes through the tunnel.
- Twitch sees Cloudflare egress IPs when WARP is active. This usually works fine, but shared datacenter IPs may occasionally be throttled or challenged — use at your own discretion.

---

## Clean-Room Implementation Note

TDropFarmer is developed as an independent clean-room implementation. It does not copy source code, internal structures, comments, or GraphQL collections from GPL-licensed Twitch miners. Instead, it relies on official Twitch developer specifications, self-documented protocols, and independently observed client-side telemetry endpoints.

---

## Disclaimer

This software is not affiliated, associated, authorized, endorsed by, or in any way officially connected with Twitch Interactive, Inc. Use of automated bots carries risks of account suspension. Use at your own risk.

---

## License

This project is licensed under the [MIT License](LICENSE).

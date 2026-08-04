# k6 Go Demo

A small Go web server for practicing k6 load tests. It includes REST endpoints, a simple WebSocket echo endpoint, and a lightweight P2P signaling endpoint for PvP-style experiments.

## Run The Server

```bash
go run ./cmd/server
```

Open `http://localhost:8080` in a browser to use the dummy page.

## Endpoints

- `GET /healthz`
- `GET /api/hello?name=k6`
- `GET /api/items`
- `POST /api/items`
- `GET /api/slow?ms=250`
- `GET /metrics`
- `GET /ws`
- `GET /signal?room=demo&peer=alice`

## REST Load Test

```bash
k6 run k6/rest.js
```

Run against another server:

```bash
k6 run -e BASE_URL=http://your-server:8080 k6/rest.js
```

## WebSocket Echo Load Test

```bash
k6 run k6/websocket.js
```

Run against another server:

```bash
k6 run -e WS_URL=ws://your-server:8080/ws k6/websocket.js
```

## P2P Signaling Load Test

```bash
k6 run k6/signaling.js
```

Run against another server:

```bash
k6 run -e SIGNAL_URL=ws://your-server:8080/signal k6/signaling.js
```

The `/signal` endpoint relays JSON messages between peers in the same room. It is intentionally small and only meant for testing signaling-like traffic such as WebRTC `offer`, `answer`, `candidate`, or PvP input messages.

Example message:

```json
{
  "type": "candidate",
  "to": "peer-b",
  "data": {
    "candidate": "dummy-candidate"
  }
}
```

If `to` is omitted, the server broadcasts to every other peer in the same room.

## Docker Deploy

```bash
docker compose up -d --build
```

For a home server, expose port `8080` directly or point your reverse proxy to `http://127.0.0.1:8080`. If the app is behind HTTPS, use `wss://your-domain/ws` and `wss://your-domain/signal`.

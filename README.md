# k6 Go Demo

Go로 만든 간단한 더미 웹 서버와 k6 부하테스트 예제입니다. REST API와 WebSocket을 둘 다 테스트할 수 있습니다.

## 서버 실행

```bash
go run ./cmd/server
```

브라우저에서 `http://localhost:8080`을 열면 더미 페이지가 보입니다.

## 엔드포인트

- `GET /healthz`
- `GET /api/hello?name=k6`
- `GET /api/items`
- `POST /api/items`
- `GET /api/slow?ms=250`
- `GET /metrics`
- `GET /ws`

## k6 REST 테스트

```bash
k6 run k6/rest.js
```

홈서버나 다른 주소를 대상으로 실행할 때:

```bash
k6 run -e BASE_URL=http://your-server:8080 k6/rest.js
```

## k6 WebSocket 테스트

```bash
k6 run k6/websocket.js
```

홈서버나 다른 주소를 대상으로 실행할 때:

```bash
k6 run -e WS_URL=ws://your-server:8080/ws k6/websocket.js
```

## Docker 배포

```bash
docker compose up -d --build
```

홈서버에서 방화벽 또는 리버스 프록시를 쓰는 경우 `8080` 포트를 열거나 프록시 대상에 `http://127.0.0.1:8080`을 지정하면 됩니다. HTTPS 뒤에 붙이면 WebSocket 주소는 `wss://도메인/ws`를 사용하세요.

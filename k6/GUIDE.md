# k6 부하테스트 가이드

이 문서는 k6가 처음인 사람을 위한 기초 개념과, 이 프로젝트에서 제공하는 3개 테스트(`rest.js`, `websocket.js`, `signaling.js`)를 실행하고 결과를 읽는 방법을 정리한 것입니다.

## 1. k6가 하는 일 (전체 흐름)

1. `.js` 스크립트 하나에 "가상 유저(VU, Virtual User)"가 반복 실행할 시나리오를 정의합니다.
2. k6는 설정된 수만큼 VU를 동시에 띄워서, 각 VU가 `export default function () { ... }` 안의 코드를 계속 반복 실행하게 합니다.
3. 각 요청/응답마다 `check()`로 "이 응답이 우리가 기대한 대로인가?"를 검사합니다.
4. 테스트가 끝나면 응답 시간, 성공률 같은 지표를 요약해서 터미널에 출력합니다.
5. `thresholds`에 정해둔 기준(예: 실패율 1% 미만)을 못 지키면 테스트 자체가 실패(exit code 비정상)로 끝납니다.

즉 k6는 "실제 유저 여러 명이 동시에 서비스를 쓰면 서버가 버티는가"를 시뮬레이션하는 도구입니다.

## 2. 스크립트에서 자주 보이는 요소들

| 요소 | 의미 |
|---|---|
| `VU` (Virtual User) | 가상 사용자 1명. 각자 독립적으로 스크립트를 반복 실행 |
| `iteration` | VU 한 명이 `default function`을 한 번 끝까지 실행하는 것 |
| `stages` / `duration` | 몇 초/분 동안 VU 수를 몇 명으로 유지·증감할지 |
| `check()` | 응답이 조건을 만족하는지 검사 (성공/실패만 기록, 테스트를 멈추진 않음) |
| `thresholds` | 테스트 합격/불합격 기준. 어기면 마지막에 `ERRO ... thresholds ... crossed` 출력 |
| `__ENV.XXX` | 실행 시 `-e XXX=값`으로 넘긴 환경변수를 스크립트 안에서 읽는 방법 |

## 3. 이 프로젝트의 테스트 3종

같은 서버(Go 앱)라도 테스트 스크립트마다 **대상 주소를 받는 환경변수 이름이 다릅니다.** 이걸 헷갈리면 엉뚱한 곳(로컬 8080)으로 요청이 나가서 전부 실패합니다.

| 스크립트 | 용도 | 환경변수 | 기본값(안 주면) |
|---|---|---|---|
| `k6/rest.js` | REST API(`/api/hello`, `/api/items`, `/api/slow`) 부하테스트 | `BASE_URL` | `http://localhost:8080` |
| `k6/websocket.js` | WebSocket echo(`/ws`) 부하테스트 | `WS_URL` | `ws://localhost:8080/ws` |
| `k6/signaling.js` | P2P 시그널링(`/signal`) 부하테스트 | `SIGNAL_URL` | `ws://localhost:8080/signal` |

### 실행 명령어 (`your-address:8080` 부분을 실제 서버 주소로 바꿔서 사용)

```bash
# REST API 테스트
k6 run -e BASE_URL=http://your-address:8080 k6/rest.js

# WebSocket echo 테스트 (ws://, http 아님 주의)
k6 run -e WS_URL=ws://your-address:8080/ws k6/websocket.js

# P2P 시그널링 테스트 (ws://, http 아님 주의)
k6 run -e SIGNAL_URL=ws://your-address:8080/signal k6/signaling.js
```

- REST는 `http://`, WebSocket 계열 2개는 `ws://`(또는 HTTPS 뒤라면 `wss://`)를 씁니다.
- 환경변수 이름을 스크립트에 안 맞게 주면(예: 전부 `BASE_URL`로 통일) k6는 조용히 기본값(로컬 8080)을 쓰고, 서버가 없으니 전부 실패로 끝납니다. 에러 메시지가 "왜 실패했는지"를 바로 알려주지 않는 흔한 함정입니다.

## 4. 결과 읽는 법

### 4-1. REST 테스트 (`rest.js`) 결과 예시 구조

```
  █ THRESHOLDS
    http_req_failed
    ✓ 'rate<0.01' rate=0.00%
    http_req_duration
    ✓ 'p(95)<500' p(95)=12.3ms

  █ TOTAL RESULTS
    checks_total.......: 400   ...
    checks_succeeded...: 100.00%
    checks_failed......: 0.00%

    HTTP
    http_req_duration...: avg=8ms min=2ms med=6ms max=120ms p(90)=15ms p(95)=20ms
    http_reqs...........: 400   ...
```

확인할 포인트:
- **`✓` / `✗`** — 초록 체크는 threshold 통과, `✗`면 실패. 맨 위 `THRESHOLDS` 섹션만 봐도 합격 여부를 바로 알 수 있습니다.
- **`checks_succeeded`** — `check()`에 정의한 조건(상태코드 200인가, 응답 필드가 맞는가 등)이 얼마나 통과했는지 비율.
- **`http_req_duration`** — 응답 시간 분포. `p(95)`는 "요청의 95%가 이 시간 안에 끝났다"는 뜻으로, 평균(`avg`)보다 실제 체감 성능을 더 잘 보여줍니다.
- **`http_req_failed`** — HTTP 요청 자체가 실패(타임아웃, 커넥션 에러, 5xx 등)한 비율.

### 4-2. WebSocket / Signaling 테스트 결과 구조

```
  █ THRESHOLDS
    checks
    ✗ 'rate>0.99' rate=0.00%

  █ TOTAL RESULTS
    checks_total.......: 4459421 74323.18/s
    checks_succeeded...: 0.00%
    checks_failed......: 100.00%

    ✗ websocket upgraded
      ↳  0% — ✓ 0 / ✗ 4459421

    WEBSOCKET
    ws_connecting..........: avg=238µs ...
    ws_session_duration....: avg=243µs ...
    ws_sessions............: 4459421 74323.18/s
```

확인할 포인트:
- **`✗ websocket upgraded`** — `check(response, { 'websocket upgraded': r => r.status === 101 })`가 실패했다는 뜻. WebSocket 핸드셰이크(101 Switching Protocols)조차 안 됐다는 의미로, **서버 성능 문제가 아니라 애초에 연결 자체가 안 된 것**입니다.
- **비정상적으로 높은 `checks_total`/초당 처리량** (예: 초당 7만 건) — 정상적인 WebSocket 연결이라면 연결·유지·종료에 시간이 걸려서 이렇게 빨리 반복될 수 없습니다. 이렇게 숫자가 비정상적으로 크면 "연결 시도 자체가 즉시 실패해서 반복문이 빛의 속도로 도는 중"이라는 신호입니다.
- **`data_received` / `data_sent`가 0 B** — 실제로 서버와 데이터를 주고받은 게 전혀 없다는 뜻. 즉 네트워크 요청조차 나가지 않았거나, 나가자마자 즉시 거부됐다는 의미입니다.
- 이 세 가지(0% 성공, 비정상적으로 빠른 반복, 0 B 송수신)가 같이 나오면 **거의 항상 "잘못된 주소로 접속을 시도했다"**는 뜻입니다. (환경변수 이름을 스크립트에 안 맞게 준 경우가 대표적)

### 4-3. 정상적으로 붙었을 때 결과는 어떻게 다른가

WebSocket이 실제로 연결되면:
- `ws_sessions`가 VU 수 × 반복 횟수 정도의 "상식적인" 숫자로 나옵니다 (초당 수만 건이 아니라 수십~수백 건 수준).
- `ws_session_duration`이 스크립트에 설정한 `setTimeout` 값(이 프로젝트는 5초)에 가깝게 나옵니다.
- `checks_succeeded`가 100%에 가깝게 나오고 `websocket upgraded` 체크가 통과합니다.

## 5. 요약 체크리스트

테스트 돌리기 전에:
1. 서버가 실제로 대상 주소:포트에서 응답하는지 `curl`로 먼저 확인 (`curl http://<주소>:8080/api/items`)
2. 스크립트에 맞는 환경변수 이름을 쓰고 있는지 확인 (`BASE_URL` / `WS_URL` / `SIGNAL_URL`)
3. WebSocket 계열은 스킴이 `ws://`(또는 `wss://`)인지 확인 — `http://`를 넣으면 안 됨

결과 볼 때:
1. 맨 위 `THRESHOLDS` 섹션의 `✓`/`✗`로 합격 여부 먼저 확인
2. `✗`가 있으면 관련 `check` 이름과 성공/실패 개수(`↳ X% — ✓ n / ✗ m`) 확인
3. WebSocket 계열에서 `data_received`/`data_sent`가 0이고 처리량이 비정상적으로 크면, 성능 문제가 아니라 연결 대상 주소가 틀렸다는 신호로 먼저 의심

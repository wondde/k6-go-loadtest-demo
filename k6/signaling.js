import ws from 'k6/ws';
import { check } from 'k6';

export const options = {
  scenarios: {
    p2p_signaling: {
      executor: 'constant-vus',
      vus: 20,
      duration: '1m',
    },
  },
  thresholds: {
    checks: ['rate>0.95'],
  },
};

const SIGNAL_URL = __ENV.SIGNAL_URL || 'ws://localhost:8080/signal';

export default function () {
  const room = `room-${Math.floor((__VU - 1) / 2)}`;
  const peer = `peer-${__VU}-${__ITER}`;
  const url = `${SIGNAL_URL}?room=${encodeURIComponent(room)}&peer=${encodeURIComponent(peer)}`;

  const response = ws.connect(url, {}, (socket) => {
    socket.on('open', () => {
      socket.send(JSON.stringify({
        type: 'input',
        data: { seq: __ITER, x: __VU, y: Date.now() % 1000 },
      }));
    });

    socket.on('message', (raw) => {
      const msg = JSON.parse(raw);
      check(msg, {
        'signal message has type': (value) => typeof value.type === 'string' && value.type.length > 0,
        'signal message has room': (value) => value.room === room,
      });
    });

    socket.setInterval(() => {
      socket.send(JSON.stringify({
        type: 'candidate',
        data: { candidate: `candidate-${__VU}-${Date.now()}` },
      }));
    }, 1000);

    socket.setTimeout(() => socket.close(), 5000);
  });

  check(response, {
    'signal websocket upgraded': (r) => r && r.status === 101,
  });
}

import ws from 'k6/ws';
import { check } from 'k6';

export const options = {
  scenarios: {
    websocket_echo: {
      executor: 'constant-vus',
      vus: 20,
      duration: '1m',
    },
  },
  thresholds: {
    checks: ['rate>0.99'],
  },
};

const WS_URL = __ENV.WS_URL || 'ws://localhost:8080/ws';

export default function () {
  const response = ws.connect(WS_URL, {}, (socket) => {
    socket.on('open', () => {
      socket.send('ping');
      socket.setInterval(() => socket.send(`hello-${__VU}-${Date.now()}`), 1000);
    });

    socket.on('message', (message) => {
      check(message, {
        'websocket returns pong or echo': (value) => value === 'pong' || value.startsWith('echo: hello-'),
      });
    });

    socket.setTimeout(() => socket.close(), 5000);
  });

  check(response, {
    'websocket upgraded': (r) => r && r.status === 101,
  });
}

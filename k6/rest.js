import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  stages: [
    { duration: '30s', target: 20 },
    { duration: '1m', target: 20 },
    { duration: '30s', target: 0 },
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<500'],
  },
};

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

export default function () {
  const hello = http.get(`${BASE_URL}/api/hello?name=k6`);
  check(hello, {
    'hello status is 200': (r) => r.status === 200,
    'hello has message': (r) => r.json('message') === 'hello, k6',
  });

  const items = http.get(`${BASE_URL}/api/items`);
  check(items, {
    'items status is 200': (r) => r.status === 200,
    'items returns list': (r) => {
      const body = r.json();
      return Array.isArray(body) && body.length === 10;
    },
  });

  const created = http.post(
    `${BASE_URL}/api/items`,
    JSON.stringify({ name: `item-${__VU}-${__ITER}` }),
    { headers: { 'Content-Type': 'application/json' } },
  );
  check(created, {
    'create status is 201': (r) => r.status === 201,
    'created item has id': (r) => Number(r.json('id')) > 0,
  });

  const slow = http.get(`${BASE_URL}/api/slow?ms=150`);
  check(slow, {
    'slow status is 200': (r) => r.status === 200,
  });

  sleep(1);
}

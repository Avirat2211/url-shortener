// Create-path load test: every iteration shortens a *new* URL, so this measures
// the insert path rather than the dedup path.
//   k6 run -e BASE_URL=http://localhost:9808 loadtest/create.js
import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:9808';

export const options = {
  vus: Number(__ENV.VUS || 50),
  duration: __ENV.DURATION || '30s',
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<200'],
  },
};

export default function () {
  const payload = JSON.stringify({
    long_url: `https://example.com/${__VU}/${__ITER}/${Math.random().toString(36).slice(2)}`,
    user_id: `user-${__VU}`,
  });
  const res = http.post(`${BASE_URL}/create-short-url`, payload, {
    headers: { 'Content-Type': 'application/json' },
  });
  check(res, { 'status is 200': (r) => r.status === 200 });
}

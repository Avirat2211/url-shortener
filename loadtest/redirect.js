// Redirect-path load test: creates a pool of short URLs in setup(), then
// resolves random ones without following the redirect.
//   k6 run -e BASE_URL=http://localhost:9808 loadtest/redirect.js
import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:9808';
const POOL = Number(__ENV.POOL || 500);

export const options = {
  vus: Number(__ENV.VUS || 100),
  duration: __ENV.DURATION || '30s',
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<100'],
  },
};

export function setup() {
  const codes = [];
  const run = Date.now();
  for (let i = 0; i < POOL; i++) {
    const res = http.post(
      `${BASE_URL}/create-short-url`,
      JSON.stringify({ long_url: `https://example.com/redirect/${run}/${i}`, user_id: 'loadtest' }),
      { headers: { 'Content-Type': 'application/json' } },
    );
    if (res.status === 200) {
      codes.push(res.json('short_url').split('/').pop());
    }
  }
  if (codes.length === 0) throw new Error('setup created no short URLs');
  return { codes };
}

export default function (data) {
  const code = data.codes[Math.floor(Math.random() * data.codes.length)];
  const res = http.get(`${BASE_URL}/${code}`, { redirects: 0 });
  check(res, { 'status is 302': (r) => r.status === 302 });
}

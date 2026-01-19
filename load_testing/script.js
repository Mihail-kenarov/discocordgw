import http from 'k6/http';
import { check } from 'k6';

export const options = {
  vus: 500,
  duration: '10s',
  thresholds: {
    http_req_failed: ['rate<0.05'], // less than 5% request failures
    http_req_duration: ['p(95)<500'], // 95% of requests must complete under 500ms
  },
};

export default function () {
  const res = http.get('http://localhost:8090', {
    headers: { "X-Load-Test": "bypass" }
  });
  check(res, { 'health OK': (r) => r.status === 200 });
}

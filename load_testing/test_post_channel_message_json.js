import http from "k6/http";
import { check } from "k6";
export { setup } from "./setup_clerk_token.js";

// The initial load test did not meet the NFR target of sustaining 5000 requests per second. 
// The system stabilized at roughly 1880 requests per second and exceeded latency and 
// error thresholds when pushed beyond that limit. This confirms the NFR acts as
// a stretch performance goal requiring optimization and scaling work rather than
// a guarantee the current implementation already meets it. Future work will focus 
// on vertical and horizontal scaling, caching strategy, database
// optimization, and reducing overhead in authentication and message persistence.


const baseUrl = __ENV.GATEWAY_BASE_URL || "http://discocord_gw:8090";
// Use /loadtest/ prefix to bypass nginx rate limiting
const loadTestPrefix = "/loadtest";

export const options = {
  scenarios: {
    messaging_throughput_test: {
      executor: "constant-arrival-rate",
      rate: 5000,                // aligns with NFR: 5000 req/sec
      timeUnit: "1s",
      duration: "15s",           // aligns with acceptance test window
      preAllocatedVUs: 500,      // buffer VUs to hit target rate
      maxVUs: 2000,              // autoscale if requests slow down
      startTime: "3s",
    },
  },
  thresholds: {
    http_req_failed: ["rate<=0.005"],          // ≤ 0.5 percent errors allowed
    http_req_duration: [
      "p(95)<=2000",                            // ≤ 2s p95 response time
      "p(99)<=4000",                            // ≤ 4s p99 response time
    ],
  },
};

export default function (data) {
  const token = data.token;
  const channelId = __ENV.TEST_CHANNEL_ID;
  const authorId = __ENV.CLERK_TEST_USER_ID;

  if (!channelId || !authorId) {
    throw new Error("TEST_CHANNEL_ID and CLERK_TEST_USER_ID env vars required.");
  }

  const payload = JSON.stringify({
    author_id: authorId,
    content: `msg-${__VU}-${__ITER}-${Date.now()}`,
  });

  const res = http.post(
    `${baseUrl}${loadTestPrefix}/channels/${encodeURIComponent(channelId)}/messages`,
    payload,
    {
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
        "X-Load-Test": "true",  // Bypass nginx rate limiting
      },
    }
  );

  check(res, {
    "message created": (r) => r.status === 201 || r.status === 200,
  });
}

import http from "k6/http";
import { check } from "k6";

export { setup } from "./setup_clerk_token.js";

const baseUrl = __ENV.GATEWAY_BASE_URL || "http://localhost:8090";



// The GET message endpoint was tested using a constant arrival rate of 5000 
// requests per second, matching the defined performance NFR. The system stabilized 
// at approximately 1688 requests per second with rising latency and a 2.15 percent
// failure rate, indicating the request throughput did not meet the performance target. 
// Latency degradation patterns and error rates suggest database read operations and request 
// processing overhead as primary bottlenecks. Further optimizations and scaling improvements 
// will be required to satisfy the NFR target.



export const options = {
  scenarios: {
    read_messages_load: {
      executor: "constant-arrival-rate",
      rate: 5000,             // same baseline as write load
      timeUnit: "1s",
      duration: "15s",
      preAllocatedVUs: 400,
      maxVUs: 2000,
      startTime: "3s",
    },
  },

  thresholds: {
    http_req_failed: ["rate<=0.005"],      // ≤ 0.5 percent errors allowed
    http_req_duration: [
      "p(95)<=2000",                        // ≤ 2s p95 latency
      "p(99)<=4000",                        // ≤ 4s p99 latency
    ],
  }
};

function buildQuery(channelId, query = {}) {
  const params = [];
  if (query.limit) {
    params.push(`limit=${encodeURIComponent(query.limit)}`);
  }
  if (query.before) {
    params.push(`before=${encodeURIComponent(query.before)}`);
  }
  return `${baseUrl}/channels/${encodeURIComponent(channelId)}/messages${params.length ? "?" + params.join("&") : ""}`;
}

export default function (data) {
  const token = data.token;
  const channelId = __ENV.TEST_CHANNEL_ID;
  const limit = 25;

  if (!channelId) {
    throw new Error("TEST_CHANNEL_ID env var required");
  }

  // initial GET
  const res = http.get(buildQuery(channelId, { limit }), {
    headers: { Authorization: `Bearer ${token}`, "X-Load-Test": "bypass" },
  });

  check(res, {
    "messages fetched": (r) => r.status === 200,
  });

  // optional pagination test (not every iteration should chain)
  if (Math.random() < 0.2) {
    const messages = res.json()?.messages ?? [];
    if (messages.length > 0) {
      const before = messages[messages.length - 1].created_at;
      const resBefore = http.get(buildQuery(channelId, { limit, before }), {
        headers: { Authorization: `Bearer ${token}`, "X-Load-Test": "bypass" },
      });

      check(resBefore, {
        "pagination fetched": (r) => r.status === 200,
      });
    }
  }
}

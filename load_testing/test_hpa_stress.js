import http from "k6/http";
import { check } from "k6";

// Reuse the existing setup to get a valid token
export { setup } from "./setup_clerk_token.js";

const baseUrl = __ENV.GATEWAY_BASE_URL || "http://localhost:8090";

// Stress test configuration designed to trigger HPA
// We ramp up to a high arrival rate and hold it for enough time 
// for metrics to be scraped and pods to scale up.
export const options = {
    scenarios: {
        stress_hpa: {
            executor: "ramping-vus",
            startVUs: 10,
            stages: [
                { target: 100, duration: "1m" },   // Warm up
                { target: 1000, duration: "2m" },  // Ramp to 1000 concurrent users
                { target: 1000, duration: "5m" },  // Sustain
                { target: 100, duration: "1m" },   // Ramp down
                { target: 0, duration: "1m" },    // Cool down
            ],
        },
    },
    thresholds: {
        // We expect some failures during heavy scaling/stress, so high tolerance
        http_req_failed: ["rate<0.2"],
        http_req_duration: ["p(95)<5000"], // Allow 5s latency under stress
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
        // If no channel ID provided, just hit health check or root to stress GW
        // But ideally we want to hit the specific service
        console.warn("TEST_CHANNEL_ID not set. Hitting root endpoint.");
        http.get(`${baseUrl}/`, { headers: { Authorization: `Bearer ${token}`, "X-Load-Test": "bypass" } });
        return;
    }

    // GET messages
    const res = http.get(buildQuery(channelId, { limit }), {
        headers: { Authorization: `Bearer ${token}`, "X-Load-Test": "bypass" },
    });

    check(res, {
        "status is 200": (r) => r.status === 200,
    });
}

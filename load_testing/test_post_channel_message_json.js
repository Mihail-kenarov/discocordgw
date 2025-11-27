import http from "k6/http";
import { check } from "k6";

export { setup } from "./setup_clerk_token.js";

const baseUrl = __ENV.GATEWAY_BASE_URL || "http://localhost:8090";

export const options = {
  scenarios: {
    postChannelMessages: {
      startTime: "3s",
      executor: "constant-vus",
      vus: 1500,
      duration: "10s",
    },
  },
};

export default function (data) {
  const token = data.token;
  const channelId = __ENV.CHAT_TEST_CHANNEL_ID || __ENV.TEST_CHANNEL_ID;
  const authorId = __ENV.CLERK_TEST_USER_ID;

  if (!channelId) {
    throw new Error("CHAT_TEST_CHANNEL_ID or TEST_CHANNEL_ID env var required");
  }
  if (!authorId) {
    throw new Error("CLERK_TEST_USER_ID env var required");
  }

  const payload = JSON.stringify({
    author_id: authorId,
    content: `k6-json-message-${__VU}-${__ITER}-${Date.now()}`,
  });

  const res = http.post(
    `${baseUrl}/channels/${encodeURIComponent(channelId)}/messages`,
    payload,
    {
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
    }
  );

  check(res, {
    "json message sent": (r) => r.status === 201 || r.status === 200,
  });

  const bodyLength = res.body ? res.body.length : 0;

  console.log("JSON message status:", res.status, "body length:", bodyLength);
}

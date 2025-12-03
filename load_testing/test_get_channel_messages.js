import http from "k6/http";
import { check } from "k6";

export { setup } from "./setup_clerk_token.js";

const baseUrl = __ENV.GATEWAY_BASE_URL || "http://localhost:8090";

export const options = {
  vus: 200,
  iterations: 200,
  duration: "10s",
};

function buildQuery(channelId, query = {}) {
  const params = [];
  if (query.limit) {
    params.push(`limit=${encodeURIComponent(String(query.limit))}`);
  }
  if (query.before) {
    params.push(`before=${encodeURIComponent(String(query.before))}`);
  }
  const qs = params.length > 0 ? `?${params.join("&")}` : "";
  return `${baseUrl}/channels/${encodeURIComponent(channelId)}/messages${qs}`;
}

export default function (data) {
  const token = data.token;
  const channelId = __ENV.TEST_CHANNEL_ID;

  if (!channelId) {
    throw new Error("TEST_CHANNEL_ID env var required");
  }

  const limit = Number(25);
  const mainUrl = buildQuery(channelId, { limit });

  const res = http.get(mainUrl, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  const body = res.json();
  const messages = body?.messages ?? [];
  const withinLimit = Array.isArray(messages) ? messages.length <= limit : false;

  check(res, {
    "messages fetched": (r) => r.status === 200,
    "respect limit": () => withinLimit,
  });
  let chained = false;

  if (Array.isArray(messages) && messages.length > 0) {
    const last = messages[messages.length - 1];
    const before = last.created_at || last.id;
    if (before) {
      chained = true;
      const nextRes = http.get(
        buildQuery(channelId, { limit: limit, before }),
        {
          headers: {
            Authorization: `Bearer ${token}`,
          },
        }
      );

      check(nextRes, {
        "messages before fetched": (r) => r.status === 200,
        "before respects limit": () => {
          const nextMessages = nextRes.json()?.messages ?? [];
          return Array.isArray(nextMessages) ? nextMessages.length <= limit : false;
        },
      });
    }
  }

  console.log(
    "Get messages status:",
    res.status,
    "message count:",
    messages.length,
    "chained before call:",
    chained
  );
}

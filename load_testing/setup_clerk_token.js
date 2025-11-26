// load_testing/setup_clerk_token.js
import http from "k6/http";

export function setup() {
  const key = __ENV.CLERK_SECRET_KEY;
  const userId = __ENV.CLERK_TEST_USER_ID;

  // 1. Create session for test user
  const sessionRes = http.post(
    "https://api.clerk.com/v1/sessions",
    JSON.stringify({
      user_id: userId,
      strategy: "ticket",
    }),
    {
      headers: {
        Authorization: `Bearer ${key}`,
        "Content-Type": "application/json",
      },
    }
  );

  const sessionId = sessionRes.json().id;

  // 2. Create JWT token from session
  const tokenRes = http.post(
    `https://api.clerk.com/v1/sessions/${sessionId}/tokens`,
    null,
    {
      headers: {
        Authorization: `Bearer ${key}`,
        "Content-Type": "application/json",
      },
    }
  );

  return { token: tokenRes.json().jwt };
}

export default function () {
  // No default test here — tests import this setup file.
}

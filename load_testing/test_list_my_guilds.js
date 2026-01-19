import http from "k6/http";
import { check } from "k6";

export const options = {
  vus: 100,
  iterations: 400,
  duration: "10s",
};

export { setup } from "./setup_clerk_token.js";

export default function (data) {
  const token = data.token;
  const userId = __ENV.CLERK_TEST_USER_ID;

  if (!userId) {
    throw new Error("CLERK_TEST_USER_ID env var required");
  }

  const res = http.get(
    `http://localhost:8090/my/guilds?userId=${encodeURIComponent(userId)}`,
    {
      headers: {
        Authorization: `Bearer ${token}`,
        "X-Load-Test": "bypass",
      },
    }
  );

  check(res, {
    "listed guilds successfully": (r) => r.status === 200,
  });

  console.log("List guilds status:", res.status, "body length:", res.body?.length);
}

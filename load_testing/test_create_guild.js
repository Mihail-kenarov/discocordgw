// load_testing/test_create_guild.js
import http from "k6/http";
import { check } from "k6";

export { setup } from "./setup_clerk_token.js";
export default function (data) {
  const token = data.token;

  const payload = {
    name: `k6-auto-guild-${Math.floor(Math.random() * 100000)}`,
    ownerId: __ENV.CLERK_TEST_USER_ID,
  };

  const res = http.post(
    "http://localhost:8090/guilds",
    JSON.stringify(payload),
    {
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
    }
  );

  check(res, {
    "guild created successfully": (r) => r.status === 201 || r.status === 200,
  });

  console.log("Create guild status:", res.status, "body:", res.body);
}

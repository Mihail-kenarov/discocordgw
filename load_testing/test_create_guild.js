// load_testing/test_create_guild.js
import http from "k6/http";
import { check } from "k6";
export { setup } from "./setup_clerk_token.js";

export const options = {
  vus: 1500,
  duration: "10s",
};

export default function (data) {
  const token = data.token;

  const payload = {
    name: `k6-auto-guild-${Math.floor(Math.random() * 1000000000)}`,
    ownerId: __ENV.CLERK_TEST_USER_ID,
  };

  const res = http.post("http://localhost:8090/guilds", payload, {
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/x-www-form-urlencoded",
      "X-Load-Test": "bypass",
    },
  });

  check(res, {
    "guild created successfully": (r) => r.status === 201 || r.status === 200,
  });

  console.log("Create guild status:", res.status, "body:", res.body);
}

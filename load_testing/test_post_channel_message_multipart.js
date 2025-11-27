import http from "k6/http";
import { check } from "k6";
import encoding from "k6/encoding";

export { setup } from "./setup_clerk_token.js";

const baseUrl = __ENV.GATEWAY_BASE_URL || "http://localhost:8090";
const attachmentBinary = encoding.b64decode(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR4nGNgYAAAAAMAASsJTYQAAAAASUVORK5CYII="
);

export const options = {
  vus: 1000,
  duration: "15s",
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

  const payload = {
    author_id: authorId,
    content: `k6-multipart-message-${__VU}-${__ITER}-${Date.now()}`,
    attachment: http.file(attachmentBinary, "k6-load-test.png", "image/png"),
  };

  const res = http.post(
    `${baseUrl}/channels/${encodeURIComponent(channelId)}/messages`,
    payload,
    {
      headers: {
        Authorization: `Bearer ${token}`,
      },
    }
  );

  check(res, {
    "multipart message sent": (r) => r.status === 201 || r.status === 200,
  });

  const attachment = res.json("attachment");
  const attachmentUrl =
    attachment && typeof attachment === "object" ? attachment.url : null;

  console.log(
    "Multipart message status:",
    res.status,
    "attachment url set:",
    Boolean(attachmentUrl)
  );
}

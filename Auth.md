## Discocord Auth Architecture (Gateway-Centric)

This document explains how authentication is enforced in the Discocord stack after the recent changes, with the API Gateway as the single point of auth using Clerk.

---

## High-level Model

- The **gateway (`DiscocordGW`) is the only component that validates authentication tokens** from clients.
- The gateway expects a **JWT Bearer token** in the `Authorization` header:
  - `Authorization: Bearer <JWT>`
  - The token is validated by **delegating to Clerk’s backend API** using `CLERK_SECRET_KEY`. This is “Option 2” (backend verification).
  - The JWT’s `sub` (“subject”) claim is treated as the **user’s ID**. If Clerk also returns `user_id`, that is used as a fallback.
- Once validated, the gateway **injects the authenticated user ID into a header**:
  - `X-User-ID: <subject-from-JWT>`
- All downstream services (US = user service, CS = chat service, GS = guild service) should **trust only `X-User-ID`** for the caller’s identity and **ignore client-supplied user IDs** in bodies/queries for operations where identity matters.

The goal: **only the gateway deals with auth**, so individual services stay simpler and don’t need to know about tokens.

---

## Gateway (`DiscocordGW`) Changes

File: `main.go`

### Gateway Auth (Clerk backend verification)

- New envs read in `main()`:
  - `CLERK_SECRET_KEY` (required). Gateway refuses to start without it.
  - `CLERK_API_URL` (optional, defaults to `https://api.clerk.com`). Trailing slash is trimmed.
  - `CLERK_JWKS_URL` (optional). If provided, the gateway will try verifying JWTs locally against this JWKS before falling back to Clerk’s backend verify.

### Auth Middleware

Functions at the bottom of `main.go`:

#### `authMiddleware(cfg clerkConfig) gin.HandlerFunc`

- Registered globally:
  ```go
  router.Use(authMiddleware(authConfig))
  ```

- For each incoming request:
  1) **Public-path check**:
     - Calls `isPublicPath(c.FullPath(), c.Request.URL.Path)`.
     - Currently only `/` (the health-check route) is public.
     - If the path is public:
       - `c.Next()` (no auth required).
  2) **Protected routes**:
     - Reads `Authorization` header.
     - Calls `validateWithClerk(header, cfg)`:
        - Extracts the Bearer token.
        - First tries to validate via JWKS (if `CLERK_JWKS_URL` is set); if that fails or is not set, falls back to Clerk’s backend verify endpoint.
        - Extracts the authenticated user ID (prefers `claims.sub`; falls back to `user_id`).
     - On error:
       - Returns `401 Unauthorized` with a JSON error and aborts the request.
     - On success:
       - Stores the user ID in the Gin context (`c.Set("userID", userID)`).
       - Sets a header to pass downstream:
         - `c.Request.Header.Set("X-User-ID", userID)`.
       - Calls `c.Next()` to let the request proceed to the route/handler and reverse proxy.

#### `isPublicPath(fullPath, rawPath string) bool`

- Decides which routes **do not require auth**.
- Current behavior:
  - Treats `/` as public (health-check: “API Gateway is running”).
  - Everything else goes through auth.
- You can expand this function later if you need:
  - e.g., specific webhook paths or static assets that must be reachable without auth.

#### `validateWithClerk(header, cfg clerkConfig) (string, error)`

- Steps:
  1) Calls `extractBearerToken` to parse `Authorization` header.
  2) Calls `verifyWithClerk(token, cfg)`:
     - If `CLERK_JWKS_URL` is set, first tries to validate the JWT locally using that JWKS.
     - If JWKS validation is not configured or fails, falls back to Clerk’s `/v1/sessions/verify` with `CLERK_SECRET_KEY` (and optional `CLERK_API_URL`).
     - Extracts `claims.sub` or `user_id`.
  3) Returns the extracted user ID as the authenticated identity.

- Any parse/validation issue results in a 401 with an error like:
  - `"missing Authorization header"`
  - `"invalid Authorization header"`
  - `"clerk verify failed: ..."`
  - `"clerk verify missing user id"`

#### `extractBearerToken(header string) (string, error)`

- Parses values like `Bearer <token>`:
  - Splits on first space.
  - Case-insensitive on the word `Bearer`.
  - Trims whitespace around the token.
- Errors if:
  - Header is empty.
  - Format is not `Bearer <token>`.

### Reverse Proxy Behavior

- The existing `reverseProxy` handler is unchanged except that the **incoming request headers now include `X-User-ID`** (if authenticated).
- The gateway does **not** modify bodies or query parameters (identity info in payloads is ignored by services where it matters, see below); instead, only the `X-User-ID` header is authoritative.

---

## Downstream Services and `X-User-ID`

The services were adapted to **trust the `X-User-ID` header** from the gateway. The idea is:

- **Gateway**: Validate JWT, set `X-User-ID`.
- **Services**: Read `X-User-ID` and:
  - Reject requests where it’s missing (for protected operations).
  - Use it as the canonical user identity instead of any user ID in the request body or query.

Below is how each service uses this header conceptually.

### Chat Service (`DiscoCordCS`)

Key file: `internal/controllers/message_controller.go`

- `CreateMessage` route:
  - Reads `X-User-ID` from the request header.
  - If missing:
    - `401 Unauthorized: "missing authenticated user"`.
  - For `multipart/form-data`:
    - `bindMultipartRequest` now receives the `userID`.
    - Sets `req.AuthorID = userID`.
  - For JSON:
    - Binds the JSON body.
    - **Overwrites any client-supplied `author_id`**:
      - `req.AuthorID = userID`.
  - This ensures users can only post messages as themselves; they cannot spoof `author_id` in the payload.

- Reading messages (`GetMessages`):
  - Currently does not require `X-User-ID`; it treats message reads as public or at least not identity-bound at the controller layer.

### Guild Service (`DiscoCordGS`)

Key file: `internal/controllers/guild_controller.go`

- `CreateGuild`:
  - Reads `X-User-ID` as the **owner ID**.
  - If `X-User-ID` is missing:
    - `401 Unauthorized: "missing authenticated owner"`.
  - If `name` is empty:
    - `400 Bad Request: "name is required"`.
  - Constructs the request to the service using that owner ID.

- `ListMyGuilds`:
  - Reads `X-User-ID` and uses it to look up guilds for that user.
  - If `X-User-ID` is missing:
    - `401 Unauthorized: "missing authenticated user"`.

- `DeleteGuild`:
  - Reads the guild ID from the path (e.g. `/guilds/:id`).
  - Reads `X-User-ID` as the **owner ID performing the delete**.
  - If header missing:
    - `401 Unauthorized: "missing authenticated owner"`.
  - If guild ID empty:
    - `400 Bad Request: "guild id required"`.
  - Service-level logic then decides if the user is allowed to delete that guild.

### User Service (`DiscoCordUS`)

Key file: `internal/controllers/user_controller.go`

- Introduced a helper:
  ```go
  authUserID := func(c *gin.Context) (string, bool) {
      userID := strings.TrimSpace(c.GetHeader("X-User-ID"))
      if userID == "" {
          fail(c, http.StatusUnauthorized, errors.New("missing authenticated user"))
          return "", false
      }
      return userID, true
  }
  ```
  - Many handlers call this first; if it fails, they return without processing.

- Endpoints that now require `X-User-ID`:
  - `GET /users` (lookup by IDs).
  - `GET /users/guild_members/:ids`.
  - `GET /users/:id/personal-data`.
  - `POST /users` (create user).
  - `DELETE /users/:id` (delete user).
  - `PUT /users/:id` (update user).

- Identity enforcement:

  - **Create user (`POST /users`)**:
    - Auth required (`authUserID`).
    - The `User.Id` field is set to the authenticated ID:
      - e.g. `newUser.Id = userID`.
    - The client cannot pick an arbitrary ID in the body.

  - **Personal data (`GET /users/:id/personal-data`)**:
    - Auth required.
    - Path ID must match `X-User-ID`:
      - If they differ → `403 Forbidden ("forbidden")`.
    - Prevents a user from requesting other users’ personal data.

  - **Delete user (`DELETE /users/:id`)**:
    - Auth required.
    - Path ID must match `X-User-ID`.
    - Only the authenticated user can delete their own account.

  - **Update user (`PUT /users/:id`)**:
    - Auth required.
    - Path ID must match `X-User-ID`.
    - `updatedUser.Id` is forced to the authenticated ID.
    - Prevents a user from updating another user’s profile.

- Lookup endpoints (`/users`, `/users/guild_members/:ids`):
  - Still allow querying multiple IDs, but require the caller to be authenticated.
  - They don’t restrict which IDs can be looked up; they just require a valid identity.

---

## End-to-End Request Flow

Here’s what happens when a logged-in user creates a message from the frontend:

1. **Frontend** (DiscocordFE / browser):
   - User is authenticated via Clerk (or another provider).
   - Frontend obtains a JWT (or session token) from the auth provider.
   - Frontend sends:
     - `POST http://gateway:8080/channels/<id>/messages`
     - Headers:
       - `Authorization: Bearer <JWT>`
       - `Content-Type: application/json` (or multipart)
     - Body:
       - May contain `content`, but any `author_id` is ignored.

2. **Gateway (DiscocordGW)**:
   - `authMiddleware` intercepts the request:
     - Validates the JWT by calling Clerk (`POST /v1/sessions/verify`) using `CLERK_SECRET_KEY`.
     - Extracts the `sub` claim as `userID` (falls back to `user_id` if present).
     - Sets `X-User-ID: <userID>`.
   - Proxies the request to the chat service (`DiscocordCS`) with the header attached.

3. **Chat Service (DiscocordCS)**:
   - `CreateMessage` controller:
     - Reads `X-User-ID` into `userID`.
     - If absent → `401 Unauthorized`.
     - For JSON: binds the body and sets `req.AuthorID = userID`.
     - For multipart: `bindMultipartRequest` also uses `userID` as `AuthorID`.
   - Service saves the message under that author ID.

4. **Response**:
   - Chat service responds with the created message.
   - Gateway just relays the response back to the client.

At no point can the client convince the system to treat them as another user, because:

- Gateway controls `X-User-ID` based on the JWT.
- Services ignore caller-supplied IDs where identity matters.

---

## Configuration Summary

To run the system with this auth setup:

- **Gateway (`DiscocordGW`)**:
  - Set `CLERK_SECRET_KEY` to your Clerk secret key (sk_*).
  - Optional: set `CLERK_API_URL` (defaults to `https://api.clerk.com`).
  - Clients must send `Authorization: Bearer <JWT>` with a `sub` claim. The token should be a Clerk-issued session/JWT that Clerk can verify.

- **Services (US/CS/GS)**:
  - No direct JWT config necessary.
  - They expect the gateway (or any upstream reverse proxy you trust) to set `X-User-ID`.

If you later switch to local verification (JWKS) instead of backend calls, you can:

- Keep this model and have the gateway validate provider-issued JWTs using their public keys, still extracting the user ID and injecting `X-User-ID`.
- Or adapt the validator to pull the Clerk JWKS and verify RS256-signed tokens locally.

---

## Extending/Adjusting Auth

A few natural next steps you might consider:

- **More public routes**:
  - Update `isPublicPath` if you need unauthenticated routes (e.g., webhooks).

- **Roles/permissions**:
  - You could add role/permissions claims to JWTs (e.g., `roles`) and pass them via headers like `X-User-Roles` to services.

- **Service-to-service auth**:
  - If services might be exposed directly someday, you may additionally want mTLS or service tokens. Right now, the assumption is that all traffic to services goes through the gateway in a trusted network.

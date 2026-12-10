# Session data

## Direct sessions

| Data | Lifetime |
| --- | --- |
| Host invitation | An `eclipse2:` code contains up to six tunnel UDP endpoints, the host's ephemeral X25519 public key and a random tunnel secret. The host waits up to five minutes for one guest. |
| Guest identity | An ephemeral X25519 key pair generated for the join attempt. The host receives the public key in an authenticated UDP message. |
| Peer state | In-memory AmneziaWG configuration, connection probe and GameStream bridge sockets. The helper owns these through the local session. |
| Component settings | Sunshine stores its settings and certificates for later sessions. Moonlight keeps direct pairing profiles per Sunshine identity and retains its shared profile for manual connections. |
| Sunshine web login | Eclipse initializes a local `Eclipse` login when the bundled Sunshine has no credentials. It stores the generated password in the user's Eclipse-managed Sunshine data directory and reveals it in the manual connection page while it matches the configured login. Existing logins and pairing records are preserved. |

Private tunnel keys stay on their originating device. Treat invitations and raw endpoints as sensitive diagnostics.

## Local diagnostic records

The development signaling process keeps records in memory until a participant closes the session or the fixed expiration deadline passes. It hashes invitation and access tokens. See the [local diagnostic API](operations.md#local-signaling-diagnostics).

| Record | Purpose |
| --- | --- |
| Session | ID, lifecycle, creation and expiration timestamps |
| Invitation | Token verifier, session ID and redemption status |
| Participant | Session ID, role, public tunnel key and optional stream address |
| Candidate set | Latest participant endpoints and generation |

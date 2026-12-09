# Session data

## Direct sessions

| Data | Lifetime |
| --- | --- |
| Host invitation | An `eclipse2:` code containing the tunnel UDP endpoint, ephemeral X25519 public key and random authorization secret. The host accepts one guest during the five-minute invitation window. |
| Guest identity | An ephemeral X25519 key pair generated for the join attempt. The host receives the public key in the authenticated UDP message. |
| Peer state | In-memory AmneziaWG configuration, connection probe and GameStream bridge sockets. The helper owns these through the local session. |
| Component settings | Sunshine settings and certificates and Moonlight pairing records are stored by the respective components for later sessions. |

Private tunnel keys stay on their originating device. Treat invitations and raw endpoints as sensitive diagnostics.

## Legacy LAN invitations

The compatibility server keeps records in memory until a participant closes the session or the fixed expiration deadline passes. It hashes invitation and access tokens. The API is described in the [operations guide](operations.md#local-signaling-prototype).

| Record | Purpose |
| --- | --- |
| Session | ID, lifecycle, creation and expiration timestamps |
| Invitation | Token verifier, session ID and redemption status |
| Participant | Session ID, role, public tunnel key and optional stream address |
| Candidate set | Latest participant endpoints and generation |

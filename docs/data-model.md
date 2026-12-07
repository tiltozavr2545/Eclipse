# Data model

The local Go prototype keeps session, invitation, participant, and candidate records in memory. It hashes invitation and access tokens and expires the entire record at a fixed deadline. The PostgreSQL schema belongs to the signaling milestone.

| Record | Purpose and lifetime |
| --- | --- |
| Session | Opaque ID, lifecycle state, creation and expiration timestamps |
| Invitation | Code verifier, session ID, expiration and redemption status |
| Participant | Session ID, host or guest role, public tunnel key |
| Candidate | Participant endpoint and generation, valid during connection setup or recovery |

Generate invitations using cryptographic randomness. Use an atomic claim to admit one guest and bound code guessing with expiration and rate limits. Require session-scoped authorization for peer updates and reject stale endpoint generations. Delete connection metadata after closure or expiration. Private tunnel keys stay on their originating device. Treat invitation codes and raw IP endpoints as sensitive diagnostic data.

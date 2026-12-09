# Eclipse repository guide

Start with the [documentation index](docs/README.md). Update the implementation plan and changelog when work lands. Write repository documentation and code comments in English. Preserve the language of existing user-facing strings.

Keep Eclipse sessions between the two desktop clients. Public signaling, STUN, and relay services are outside the product scope. Keep media and input on the direct peer tunnel. Scope routes to the peer and clean up session-owned resources on exit or restart. Treat Windows integration and NAT traversal as unverified until tested on physical Windows PCs. Keep private keys, invitation codes, endpoint logs, and personal network details out of source control.

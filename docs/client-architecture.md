# Client architecture

## Desktop application

The session controller owns the lifecycle from invitation to teardown. A Windows integration layer manages session-owned tunnel resources and streaming component processes. Test the privileges needed to create adapters and routes before choosing the installer and service model. Use host routes for peer tunnel addresses and preserve system default routes and DNS.

Keep tunnel operations behind a boundary covering setup, peer configuration, status, and teardown. Sunshine and Moonlight use the peer tunnel addresses. Validate Moonlight pairing and launch with the selected builds before choosing an automation approach. Scope Sunshine's session access to the tunnel peer and keep its administration interface local.

## Platform integration

Both desktop apps own hosting and viewing. Each installer ships Sunshine, Moonlight, and AmneziaWG. Start the components using their bundled locations and keep Eclipse's credentials, certificates, and settings in its own application data directories. The current Intel Monterey preview exercises the viewer from a reachable host.

Eclipse must coexist with an existing full-tunnel VPN. Keep ordinary traffic, system DNS, and the active VPN configuration under system control. The local AmneziaWG experiment checks TCP and UDP over two in-process peers without installing adapters or routes. See [the experiment](../experiments/tunnel/netstack_test.go).

The inner network stack does not choose the outer UDP route. Verify that the nominated gaming path reaches the peer directly on the selected network interface while the existing VPN stays active. Run STUN and path checks on the same socket the tunnel uses. If a separate direct path is unavailable, end the attempt with a diagnostic.
## Signaling and data path

Signaling exchanges session state, public keys, and candidate endpoints over TLS. STUN discovers external UDP mappings. Both peers check candidate pairs and attempt direct connection over the selected path. Keep STUN, connectivity checks, and tunnel transport on the same UDP socket in the initial integration experiment so they use the same local endpoint. Verify the experiment against the actual Windows backend. Session readiness requires an authenticated AmneziaWG handshake and successful traffic inside the tunnel. See [ICE, RFC 8445](https://www.rfc-editor.org/rfc/rfc8445.html) and [amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go).

When the path breaks, collect fresh endpoints and verify a new direct path before reporting recovery. Measure whether the selected streaming clients resume or need to reopen the stream. Bound setup and recovery with deadlines. Release session routes, adapters, and owned processes after cancellation, expiry, or failure. Recover stale session resources on restart.

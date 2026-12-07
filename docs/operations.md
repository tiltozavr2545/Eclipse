# Operations

## Validate the first milestone

Use two physical Windows PCs. Record their Windows builds and the AmneziaWG, Sunshine, and Moonlight versions. Start on a LAN or use a host with a reachable UDP endpoint. If the host is behind a router, the manual baseline may require forwarding UDP 51820 to the host. Limit the host firewall rule to the test network where possible.

Generate a distinct AmneziaWG key pair on each PC. Exchange the public keys and keep private keys in the local client configuration. The following templates show the routing and peer fields. Add the compatible AmneziaWG profile parameters required by the selected build to both interface sections. Choose unused tunnel addresses if these routes conflict with a local network.

Host configuration

```ini
[Interface]
PrivateKey = <HOST_PRIVATE_KEY>
Address = 10.77.0.1/32
ListenPort = 51820

[Peer]
PublicKey = <GUEST_PUBLIC_KEY>
AllowedIPs = 10.77.0.2/32
```

Guest configuration

```ini
[Interface]
PrivateKey = <GUEST_PRIVATE_KEY>
Address = 10.77.0.2/32

[Peer]
PublicKey = <HOST_PUBLIC_KEY>
AllowedIPs = 10.77.0.1/32
Endpoint = 192.0.2.10:51820
PersistentKeepalive = 25
```

Replace the example endpoint with the host's reachable address. Enable the host tunnel first, then the guest tunnel, and check both peers for a recent handshake. Inspect the routing table and DNS before and during the session. Scope incoming Sunshine streaming traffic to the tunnel and guest address. Keep the Sunshine administration interface local.

From the guest, run the [TCP diagnostic](../scripts/Test-EclipsePeer.ps1) after starting Sunshine and activating the tunnel. Substitute the host's tunnel IPv4 address.

```powershell
.\scripts\Test-EclipsePeer.ps1 -PeerAddress 10.77.0.1
```

Compare the reported source address and interface to the guest's tunnel configuration. The default probe targets Sunshine TCP port 47984. Use `-SunshinePort` if it differs. Exit code 0 indicates TCP reachability only. Add the host tunnel address in Moonlight, pair with Sunshine, and verify video, audio, keyboard, mouse, and gamepad. Record the negotiated resolution, frame rate, bitrate, and whether hardware encoding and decoding are active.

## Validate direct connectivity

Repeat after the traversal prototype exists on separate home networks and with a mobile connection behind CGNAT. Include a blocked direct UDP case, a brief disconnection, and an endpoint change. Verify with a local capture that media and input remain on the peer path. Check that timelines distinguish signaling, candidate checks, tunnel handshake, pairing, playback, and cleanup. Publish sanitized results with component builds and observed outcomes.

On exit, verify that session-owned processes and tunnel configuration are removed and ordinary internet access works. Repeat after interruption and restart.

## Local signaling prototype

Run `go run ./cmd/eclipse-signal` from the project directory. It binds to IPv4 loopback, uses a 15-minute session lifetime, and discards all state on restart. The JSON endpoints accept standard base64-encoded public tunnel keys. Share the invitation only with the intended guest and keep participant tokens local.

| Request | Input | Success |
| --- | --- | --- |
| `POST /sessions` | `public_key` | 201 with `session_id`, `invitation_code`, and `host_token` |
| `POST /invitations/redeem` | `invitation_code`, `public_key` | 200 with `session_id` and `guest_token` |
| `GET /sessions/{id}/peer` | Participant bearer token | 200 with the other participant's `public_key`, empty until the guest joins |
| `PUT /sessions/{id}/candidates` | Participant bearer token, `generation`, `endpoints` | 204 |
| `GET /sessions/{id}/candidates` | Participant bearer token | 200 with the other participant's latest `generation` and `endpoints` |
| `DELETE /sessions/{id}` | Participant bearer token | 204 |

A candidate publication replaces the publisher’s previous list. Start at generation 1 and increment it for each update. An empty list clears the published endpoints. The server returns generation 0 and null endpoints until the peer publishes. The server checks endpoint syntax and never sends traffic to those addresses.

The default listener is for local development. Internet deployment requires TLS, request throttling, and operational limits before exposure.

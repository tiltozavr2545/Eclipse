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

Compare the reported source address and interface to the guest's tunnel configuration. The default probe targets Sunshine TCP port 47984. For bundled Eclipse Sunshine, use `-SunshinePort 24055` and add the host tunnel address with `:24060` in Moonlight. Exit code 0 indicates TCP reachability only. Pair with Sunshine and verify video, audio, keyboard, mouse, and gamepad. Record the negotiated resolution, frame rate, bitrate, and whether hardware encoding and decoding are active.

## Validate direct connectivity

Repeat on separate home networks with public IPv4, PCP, NAT-PMP, UPnP and IPv6. Confirm that a single invitation can connect when one of the advertised addresses is filtered, including when two candidates share the same address family. Include a mobile CGNAT case without a usable host endpoint, blocked UDP, a brief disconnection, and an endpoint change. Verify with a local capture that media and input remain on the peer path. Check that timelines distinguish host endpoint selection, the tunnel handshake, pairing, playback, and cleanup. Publish sanitized results with component builds and observed outcomes.

Verify that an active UPnP mapping is renewed on the router. On exit, check that the mapping and other session-owned resources are removed, Sunshine restores any display changes, and ordinary internet access works. Repeat after interruption and restart.

While the host is waiting for a guest, verify what happens if a router changes the only advertised mapping during renewal. Eclipse should end the pending invitation and ask for a new code. With another reachable endpoint in the original code, the guest should still be able to connect through it.

Run the host VPN checks on Windows and macOS with the guest on a separate network. Create a session with the VPN already connected, then create another invitation and toggle the VPN before the guest joins. For an active stream, toggle the VPN again and check that playback continues or recovers on the same connection. Repeat with a mapped IPv4 endpoint and a public IPv6 endpoint. Check that unrelated internet traffic follows the system's VPN policy before, during, and after the session.

## Local signaling diagnostics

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

## Use self-contained direct invitations

The host application opens embedded UDP listeners and starts its bundled Sunshine. It collects public interface addresses and can obtain a temporary UDP port mapping through PCP, NAT-PMP, or UPnP. The invitation includes those addresses and ports, an ephemeral host public key and a random authorization secret. Share the code with the intended guest only. It expires after five minutes and admits one guest. The guest checks all advertised paths and runs AmneziaWG over the selected socket.

On the host, create an invitation. On the guest, paste the complete code. For a new Sunshine host, select first-time pairing and confirm completion in Moonlight. The bundled Sunshine receives the pairing PIN automatically. Eclipse verifies pairing with that Sunshine host before starting the selected stream. On later visits to the same host, leave first-time pairing off.

The embedded listener exchanges keys with the guest and requires a working incoming UDP path on the host. A public IPv6 address may still need an inbound firewall rule and an IPv6-capable guest. An IPv4 mapping must reach a public port, which requires upstream support when the gateway itself is behind CGNAT. If no host endpoint is reachable, the direct invitation cannot connect. For an existing manual forwarding rule, use `eclipse-direct -host -endpoint public-ip:port` after launching Sunshine. Keep the helper terminal open for the duration of the session.

Direct invitations start with `eclipse2:` and use GameStream base port `24060`. When running `eclipse-direct -host` with an independently launched Sunshine, set `port = 24060`, `bind_address = 127.0.0.1`, and `upnp = disabled` before creating the invitation. Leave Sunshine's `external_ip` empty or set it to `127.0.0.1` for direct mode. Use the launcher's manual Sunshine action for LAN or existing-tunnel connections.

Only the GameStream ports are bridged over the userspace tunnel. The session renews its PCP, NAT-PMP, or UPnP mapping before expiration. Normal cleanup waits for any renewal already in progress and requests deletion of the session-owned mapping.

## Host with a VPN

For automatic hosting on Windows and macOS, Eclipse keeps the session and requests to the router on the interface that supplied the advertised address or mapping. Other traffic follows the system's routing and DNS policy, including any active VPN. An explicitly forwarded endpoint supplied through `-endpoint` uses normal system routing.

If the VPN changes only the default route, the guest can use the same unexpired invitation while its advertised address and UDP port remain reachable. A VPN policy or firewall can still block direct UDP traffic. If the underlying network or advertised address changes, stop the session and share a fresh invitation.

## Diagnose and recover direct sessions

The status at the bottom of either launcher reports the observed failure. An invalid or expired invitation needs a fresh copy or a new code. A non-public router address points to another NAT upstream. A UDP probe timeout means that none of the advertised paths replied. Check that the host is still waiting and that its firewall and network allow traffic. The timeout alone cannot distinguish filtering, a stale address, or a closed host. A later AmneziaWG error means a UDP path did reply but the encrypted check failed. Local port failures and Sunshine or Moonlight startup, pairing, or playback failures have their own messages.

The Sunshine startup check waits up to 45 seconds for local TCP port `24060`. On a timeout, check `Sunshine/config/sunshine.log` under the Eclipse installation on Windows or `~/Library/Application Support/Eclipse/Host/.config/sunshine/sunshine.log` on macOS. You can also try **Ручное подключение → Запустить Sunshine** and check whether its local web interface opens at `https://localhost:24061`.

For a brief link interruption, leave both Eclipse windows open. The clients keep the tunnel alive and check whether it starts passing traffic again. If it does, Eclipse restarts the last Moonlight stream. Each client stops recovering after about 20 seconds of loss or when its user ends the session. Exchange a new invitation if the original path has become unreachable, for example after the host moves to a different network.

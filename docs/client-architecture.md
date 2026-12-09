# Client architecture

| Path | Responsibility |
| --- | --- |
| [`cmd/eclipse-windows/`](../cmd/eclipse-windows/) | Native Windows launcher |
| [`windows/`](../windows/) | Sunshine configuration and NSIS installer |
| [`macos/`](../macos/) | AppKit launcher, component paths and macOS permissions |
| [`cmd/eclipse-direct/`](../cmd/eclipse-direct/) | Shared session entry point, component startup, pairing, playback and teardown |
| [`internal/tunnel/`](../internal/tunnel/) | Invitation exchange, endpoint selection, AmneziaWG peer setup and GameStream socket forwarding |
| [`scripts/`](../scripts/) | Installer packaging, dependency staging and manual Windows TCP diagnostics |
| [`cmd/eclipse-invite/`](../cmd/eclipse-invite/), [`inviteclient/`](../inviteclient/), [`signaling/`](../signaling/), [`cmd/eclipse-signal/`](../cmd/eclipse-signal/) | Legacy LAN invitation compatibility and local signaling diagnostics |

The platform launchers pass component paths and stream options to `eclipse-direct`. The host prints the invitation on stdout. The guest receives it on stdin. The helper emits `READY` after the encrypted peer probe and local bridge setup succeed. A cancel signal or closing the input pipe ends a helper session and triggers its deferred cleanup.

## Connection path

1. The host selects a public interface address, requests a temporary UPnP UDP mapping, or uses an explicitly forwarded endpoint supplied to the helper.
2. The invitation includes the endpoint, an ephemeral X25519 public key and a random authorization secret. A single guest sends its public key directly to the host in an authenticated UDP message.
3. The helper starts AmneziaWG on the same socket. It verifies an inner payload exchange before starting the GameStream bridge.
4. The guest runs Moonlight against the local bridge at `127.0.0.1:24060`. The host bridge forwards the GameStream port family based at `24060` to its local Sunshine. The guest can pair first and choose the app, resolution, frame rate and bitrate.

The inner stack installs no system adapter, route or DNS settings. The system chooses the route for outer UDP packets. The invitation advertises the host's reachable tunnel UDP endpoint. The bundled Sunshine web interface runs locally at `https://localhost:24061` and stays outside the bridge. Verify direct connectivity with the intended VPN running and limit host firewall exposure to the intended interface when running manual tests.

The macOS launcher also accepts the older server-issued invitation format and offers manual IPv4 pairing and playback. The compatible LAN server is a standalone diagnostic command. The direct invitation path is self-contained.

# Client architecture

| Path | Responsibility |
| --- | --- |
| [`cmd/eclipse-windows/`](../cmd/eclipse-windows/) | Native Windows launcher |
| [`windows/`](../windows/) | Sunshine configuration and NSIS installer |
| [`macos/`](../macos/) | AppKit launcher, component paths and macOS permissions |
| [`cmd/eclipse-direct/`](../cmd/eclipse-direct/) | Shared session entry point, component startup, pairing, playback and teardown |
| [`internal/tunnel/`](../internal/tunnel/) | Invitation exchange, endpoint selection, AmneziaWG peer setup and GameStream socket forwarding |
| [`scripts/`](../scripts/) | Installer packaging, dependency staging and manual Windows TCP diagnostics |
| [`inviteclient/`](../inviteclient/), [`signaling/`](../signaling/), [`cmd/eclipse-signal/`](../cmd/eclipse-signal/), [`cmd/eclipse-invite/`](../cmd/eclipse-invite/) | Signaling experiments and local diagnostics |

The platform launchers pass component paths and stream options to `eclipse-direct`. The host prints the invitation on stdout. The guest receives it on stdin. The helper emits `READY` after the encrypted peer probe and local bridge setup succeed. It reports user-facing progress and errors on separate `STATUS ` and `ERROR ` lines. These messages omit invitations, secrets, component logs and network addresses. A cancel signal or closing the input pipe ends a helper session and triggers its deferred cleanup.

## Connection path

Product invitations are self-contained. The host client provides the listener and the guest client connects directly.

1. The host opens UDP listeners on available public interfaces and asks local IPv4 gateways for a temporary mapping. It tries PCP, then NAT-PMP, then UPnP. An explicitly forwarded endpoint supplied to the helper takes precedence.
2. The invitation includes up to six endpoints, an ephemeral X25519 public key and a random authorization secret. Candidates can include multiple addresses per family and a mapped route. The guest probes them with authenticated UDP messages and sends its public key over the first responsive path. The host keeps the selected listener, renews its mapping when present, and releases the unused sockets and mappings.
3. The helper starts AmneziaWG on the same socket. It verifies an inner payload exchange before starting the GameStream bridge.
4. The guest reads the Sunshine host ID through the bridge and runs Moonlight against `127.0.0.1:24060` with that host's portable profile. Eclipse imports a matching saved pairing from the previous shared profile and limits the direct profile to the loopback address. mDNS discovery and network blocking tests are disabled in these profiles. Eclipse checks paired access to the application list before starting playback. The guest can choose the app, resolution, frame rate and bitrate.

The inner stack installs no system adapter, route or DNS settings. On Windows and macOS, automatic host listeners use the interface that supplies each candidate. Gateway discovery and lease requests use the same interface as the corresponding listener. The guest uses system routing. When Eclipse creates an invitation, its bundled Sunshine binds to IPv4 loopback and requests no port mappings directly. The Sunshine web interface runs locally at `https://localhost:24061` and stays outside the bridge. The manual Sunshine action still lets clients connect over a LAN or existing tunnel. Verify direct connectivity with the intended VPN running and limit host firewall exposure to the intended interface when running manual tests.

After both peers connect, they probe each other over the existing tunnel. After two failed probes, the viewer stops and Eclipse holds the tunnel open during a recovery window of about 20 seconds. Once the authenticated path responds, Eclipse reopens the guest bridge to accept the restarted viewer's UDP sockets. The expiry of the recovery window ends the session and suggests a fresh invitation. When stopping the bundled host, the helper allows Sunshine to finish its shutdown before enforcing a timeout.

If a router changes an advertised endpoint during renewal while Eclipse is waiting for the guest, that listener stops accepting the pending invitation. Connection attempts can still use the remaining advertised listeners. Eclipse asks the host to create a fresh invitation when no usable listener remains.

The macOS launcher offers manual IPv4 pairing and playback. The repository also contains [local signaling diagnostics](operations.md#local-signaling-diagnostics) for development.

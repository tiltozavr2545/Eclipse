# Eclipse

<img src="assets/eclipse.png" width="96" height="96" alt="Eclipse app icon">

Eclipse streams a game or desktop directly between Windows and macOS. The host starts Sunshine and shares a one-use invitation. The guest enters the invitation and opens the stream in Moonlight. The shared Go helper runs AmneziaWG in userspace and forwards GameStream traffic between the peers.

| Platform | Installer | Guide |
| --- | --- | --- |
| Windows 11 x64 | `dist/Eclipse-Setup.exe` | [Windows](docs/windows-client.md) |
| macOS 14.2+ (Intel) | `dist/Eclipse-macOS-x64.dmg` | [macOS](docs/macos-client.md) |
| macOS 14.2+ (Apple Silicon) | `dist/Eclipse-macOS-arm64.dmg` | [macOS](docs/macos-client.md) |

Both desktop apps have dedicated pages for invitations, manual IPv4 connections, and stream settings. All packages include the host and guest components. An Eclipse session uses only the two desktop clients. Internet invitations can carry several UDP endpoints. The host can obtain them from public interfaces or automatically ask compatible gateways to map a port over PCP, NAT-PMP, or UPnP. See [direct invitations](docs/operations.md#use-self-contained-direct-invitations).

Hosting by invitation needs no Sunshine web account setup. Eclipse prepares the local login on first host startup. The generated credentials are available from the manual connection page.

Automatic invitations stay tied to the host interface that supplied the advertised address. A host VPN toggle can preserve the same invitation while the direct UDP path remains reachable. [Hosting with a VPN](docs/operations.md#host-with-a-vpn)

Eclipse's bundled Sunshine uses base port `24060` and listens on loopback during invitation sessions. To host a manual LAN or tunnel connection, start Sunshine from the manual connection page and enter the host's address as `IPv4:24060` on the guest.

Run `go test ./...` and `go vet ./...` from the repository root with Go 1.25 or later. The loopback tests cover the encrypted tunnel and socket forwarding. Pairing, playback, input and connectivity across separate networks still require physical-device acceptance testing.

See the [documentation index](docs/README.md) for the architecture, runbook, and implementation plan.

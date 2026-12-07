# Eclipse

Eclipse is a direct game-streaming project for Windows and macOS, with hosting and viewing planned on both platforms. The host creates a session and shares an invitation code. The guest enters the code to watch and send keyboard, mouse, or gamepad input.

Sunshine captures and encodes on the host. Moonlight receives and decodes on the guest. AmneziaWG carries their traffic over a direct encrypted peer-to-peer tunnel. A signaling service exchanges connection metadata. Sessions require a direct path and end if one cannot be established within the connection deadline.

## Status

The Go signaling prototype and manual Windows validation instructions are available. The first streaming milestone is a manually configured stream over AmneziaWG on two physical Windows PCs. See the [documentation index](docs/README.md) and [implementation plan](docs/implementation-plan.md).

## macOS development preview

The Intel macOS viewer targets macOS 12 Monterey and newer. The preview embeds Moonlight and uses a reachable host for manual streaming tests. The complete macOS installer will also bundle Sunshine and AmneziaWG. See the [macOS guide](docs/macos-client.md) for DMG installation and connection setup.

## Run the local signaling prototype

With Go 1.22 or later, run `go run ./cmd/eclipse-signal`. The prototype listens on `127.0.0.1:8080`. Run `go test ./...` to exercise the signaling flow. See [the local API](docs/operations.md#local-signaling-prototype).

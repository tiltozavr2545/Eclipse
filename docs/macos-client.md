# macOS development preview

The local preview is an Intel macOS 12 AppKit viewer with a private copy of Moonlight. It also ships the AmneziaWG daemon for component verification. The viewer leaves tunnel management to the existing system configuration in this build. It accepts a reachable Sunshine host address and runs pairing and streaming using its bundled Moonlight. Its portable working directory keeps preferences, certificates, and logs in Eclipse's application support directory.

The first release requires host and guest parity with Windows and all three bundled components. Current upstream Sunshine Intel binaries require macOS 14.2. The older Sunshine 0.19.1 Intel package targets macOS 11 but links to MacPorts libraries at fixed paths. Eclipse needs a compatible, self-contained host build and acceptance tests for capture, audio, and input. Eclipse's own AmneziaWG transport and the invitation flow are also pending.

## Build the local preview

Run `bash scripts/package-macos.sh` on an Intel Mac with Swift command-line tools and Go. The script verifies Moonlight and its source archive, builds and ad-hoc signs Eclipse, runs its self-test, and creates `dist/eclipse-viewer-preview-macos-x64.dmg`. The unmodified Moonlight 6.1.0 source archive is emitted alongside the image and the license is included in the bundle.

## Test a known host

Open Eclipse from the preview DMG. Enter the IPv4 address and published application name. First pair with the host and confirm the PIN in Sunshine, then connect. Leave the existing VPN active. This preview uses the existing network path and performs no VPN configuration.

# macOS component test

The Intel macOS 12 test DMG bundles Moonlight 6.1.0, a native Sunshine 0.23.1 build, and the AmneziaWG daemon. The AppKit interface can start the host, create a local invitation, accept an invitation, and run Moonlight. The standalone viewer preview exercises the same guest flow.

## Test a stream

1. On the host, start Sunshine. Complete the local Sunshine setup at `https://localhost:47990` and grant macOS capture and accessibility permissions if prompted.
2. On the Mac host, choose **Создать приглашение** and enter its reachable private IPv4 address. Eclipse opens a short-lived signaling listener on that address and port 8080. Send the origin and the one-time code to the guest. The corresponding Windows steps are in the [Windows runbook](windows-test.md).
3. On the Mac guest, choose **Ввести код приглашения**. Enter the origin and code. Enable the HTTP option only on a trusted LAN. After accepting the code, pair with Sunshine if needed, then select **Подключить**.

The invitation exchanges a host address and the stream uses an existing reachable path. Eclipse leaves other VPNs, system routes, and DNS under system control. This check covers the local invitation flow. Automatic AmneziaWG setup and NAT traversal remain separate milestones.

Sunshine 0.23.1 on Monterey has upstream host limitations for system audio and virtual gamepads. Confirm screen capture, audio input, and input permissions on the actual device. See the [Sunshine 0.23.1 macOS notes](https://docs.lizardbyte.dev/projects/sunshine/v0.23.1/about/setup.html#macos).

## Package for Intel Monterey

Run `bash scripts/package-macos.sh` with Swift command-line tools and Go on an Intel Mac. Set `ECLIPSE_SUNSHINE_STAGE` to a verified Sunshine build directory with `sunshine`, `assets/apps.json`, `assets/web/index.html`, and `Sunshine-LICENSE` to produce the host-and-guest test DMG. The staging script checks the Intel slice, macOS 12.0 target, and Mach-O dependencies. The DMG is ad-hoc signed.

The validated local Sunshine build used tag `v0.23.1` at commit `8b21db64fb8e8ffb9c24a412dbc66b7410699211` with its pinned submodules. It linked static Boost 1.80.0, Opus 1.5.2, miniupnpc 2.2.6, and OpenSSL 3.6.4 and used the macOS curl library. Build with `CMAKE_OSX_ARCHITECTURES=x86_64`, `CMAKE_OSX_DEPLOYMENT_TARGET=12.0`, `Boost_USE_STATIC_LIBS=ON`, `OPENSSL_USE_STATIC_LIBS=ON`, and `SUNSHINE_ASSETS_DIR_DEF=assets`. Gate `BOOST_LOG_DYN_LINK` on dynamic Boost in the upstream macOS CMake definitions. Build its web assets with the same output directory as the executable. See the [upstream build instructions](https://docs.lizardbyte.dev/projects/sunshine/v0.23.1/building/macos.html).

See the [macOS release plan](future-development.md#macos-distribution) for the two planned GitHub Release variants.

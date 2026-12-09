# Eclipse for macOS

The Intel macOS 12 DMG bundles Moonlight 6.1.0, a native Sunshine 0.23.1 build, and the AmneziaWG daemon. The AppKit interface can start the host, create a local invitation, accept an invitation, and run Moonlight. Drag Eclipse into Applications and launch it from there. For an existing LAN or manual tunnel, use the IPv4 field and the manual pairing and playback actions.

## Test a stream

1. On the host choose **Создать приглашение**. Eclipse starts its bundled Sunshine and opens the direct listener. Grant macOS capture and accessibility permissions if prompted.
2. Copy the full invitation beginning with `eclipse1:` and share it with the guest.
3. On the guest choose **Ввести код приглашения** and paste the full code. Select the first-pairing option if Moonlight has never paired with this host. Confirm pairing completion in Moonlight when prompted. Eclipse starts the stream using the resolution, frame rate, bitrate, and app selected in the main window.

The host needs a reachable incoming UDP path. The [connection details](operations.md#use-direct-invitations) describe router support, IPv6 and CGNAT.

Sunshine 0.23.1 on Monterey has upstream host limitations for system audio and virtual gamepads. Confirm screen capture, audio input, and input permissions on the actual device. See the [Sunshine 0.23.1 macOS notes](https://docs.lizardbyte.dev/projects/sunshine/v0.23.1/about/setup.html#macos).

## Package for Intel Monterey

Run `bash scripts/package-macos.sh` with Swift command-line tools and Go 1.25 or later on an Intel Mac. Set `ECLIPSE_SUNSHINE_STAGE` to a verified Sunshine build directory with `sunshine`, `assets/apps.json`, `assets/web/index.html`, and `Sunshine-LICENSE` to produce `dist/Eclipse-macOS-x64.dmg`. Set `ECLIPSE_MOONLIGHT_CACHE_DIR` to use cached, checksum-verified Moonlight archives. The upstream Moonlight source archive is staged under `dist/sources/`. The staging script checks the Intel slice, macOS 12.0 target, and Mach-O dependencies. The DMG is ad-hoc signed.

The validated local Sunshine build used tag `v0.23.1` at commit `8b21db64fb8e8ffb9c24a412dbc66b7410699211` with its pinned submodules. It linked static Boost 1.80.0, Opus 1.5.2, miniupnpc 2.2.6, and OpenSSL 3.6.4 and used the macOS curl library. Build with `CMAKE_OSX_ARCHITECTURES=x86_64`, `CMAKE_OSX_DEPLOYMENT_TARGET=12.0`, `Boost_USE_STATIC_LIBS=ON`, `OPENSSL_USE_STATIC_LIBS=ON`, and `SUNSHINE_ASSETS_DIR_DEF=assets`. Gate `BOOST_LOG_DYN_LINK` on dynamic Boost in the upstream macOS CMake definitions. Build its web assets with the same output directory as the executable. See the [upstream build instructions](https://docs.lizardbyte.dev/projects/sunshine/v0.23.1/building/macos.html).

# Eclipse for macOS

Eclipse requires macOS 14.2 or later. Use `Eclipse-macOS-x64.dmg` on Intel or `Eclipse-macOS-arm64.dmg` on Apple Silicon. Both include Moonlight 6.2.0, Sunshine 2026.914.233613, and the AmneziaWG daemon. Drag Eclipse into Applications and launch it from there.

## Find your way around

| Page | Actions |
| --- | --- |
| **Главная** | Create an invitation to share your screen or enter a code from a host. |
| **Ручное подключение** | Pair or stream over a LAN or existing tunnel. Enter the host's IPv4 address with `:24060` for Eclipse's bundled Sunshine, or enter just the address for a host on the standard Sunshine port. Use **Запустить Sunshine** to start the bundled host manually. |
| **Настройки** | Choose the resolution, frame rate, bitrate, and Sunshine app for your next connection. Choices stay in effect while Eclipse is open. The default profile is 1920×1080 at 60 FPS, automatic bitrate, and Desktop. |

The status is available on every page. **Остановить** appears while a session can be stopped.

## Sunshine web login

Eclipse creates the local Sunshine login on the first host startup and waits up to 45 seconds for Sunshine to accept connections. Streaming by invitation requires no web account setup. To sign in to the local web interface, open **Ручное подключение → Данные входа Sunshine**. The username is `Eclipse` and the password is generated for this installation. If Sunshine already has a login, use the credentials previously set in Sunshine.

## Test a stream

1. On the host choose **Создать приглашение**. Eclipse starts its bundled Sunshine and opens the direct listener. Grant macOS capture and accessibility permissions if prompted.
2. The invitation replaces **Создать приглашение** as soon as the host is ready. Use **Копировать** to share the full code. The guest has five minutes to connect. The code clears when a guest connects, the invitation expires, or the host stops the session.
3. On the guest, adjust **Настройки** if needed, then choose **Ввести код приглашения** on **Главная** and paste the full code. Select the first-pairing option if Moonlight has never paired with this host. Confirm pairing completion in Moonlight when prompted.

Eclipse keeps a separate pairing profile for each Sunshine host and reuses a matching pairing from an earlier Eclipse installation when it is available. If Eclipse reports that pairing could not be verified, select the first-pairing option when trying again.

The [self-contained invitation](operations.md#use-self-contained-direct-invitations) connects the guest directly to a reachable UDP port on the host.

If a connection fails, read the reason in the status area. During a brief interruption, leave both clients open so Eclipse can try to resume the stream. See [diagnostics and recovery](operations.md#diagnose-and-recover-direct-sessions).

Bundled Sunshine uses base port `24060` and its local web interface is at `https://localhost:24061`.

Sunshine can capture system audio via Audio Tap when Audio Sink is left blank. The bundled version does not support virtual gamepads on macOS. Confirm screen capture, audio and input permissions on the actual device. See the [Sunshine macOS notes](https://docs.lizardbyte.dev/projects/sunshine/v2026.914.233613/md_docs_2getting__started.html#macos-1).

Include macOS 14.2 in Intel host acceptance testing. The upstream Intel Sunshine executable declares 14.2, and several libraries in its bundle were built with a 15.0 deployment target.

## Build the installers

On macOS, install Swift command-line tools and Go 1.25 or later. Run `bash scripts/package-macos.sh x86_64` for Intel and `bash scripts/package-macos.sh arm64` for Apple Silicon. Without an argument the script uses the current architecture.

The script verifies the SHA-256 digests of the pinned upstream downloads, embeds the Sunshine bundle for the target architecture and the universal Moonlight bundle, and signs the result ad hoc. Use `ECLIPSE_MOONLIGHT_CACHE_DIR` or `ECLIPSE_SUNSHINE_CACHE_DIR` to reuse verified downloads. Disk images are written to `dist/` and the Moonlight source archive is copied to `dist/sources/`.

Run the Desktop checks workflow manually to build both disk images on GitHub Actions and download them as workflow artifacts.

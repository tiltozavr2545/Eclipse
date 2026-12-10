# Eclipse for Windows

Run `Eclipse-Setup.exe` on Windows 11 x64. The installer places the components in `%LOCALAPPDATA%\Programs\Eclipse` and creates an Eclipse shortcut in the Start menu. Select the desktop shortcut in the component list if you want one. Both shortcuts open the graphical launcher, `Eclipse.exe`. The installer updates existing Eclipse shortcuts when upgrading.

The package includes Sunshine 2026.914, Moonlight 6.2.0, and the shared AmneziaWG userspace helper. It also includes the official AmneziaWG 3.1.0 MSI for the manual tunnel baseline. The installer leaves the MSI available for manual use and installs no separate service. Remove Eclipse from **Settings → Apps → Installed apps**. The uninstaller removes the bundled files and its shortcuts while leaving separately created data.

## Find your way around

| Page | Actions |
| --- | --- |
| **Главная** | Create an invitation to share your screen or enter a code from a host. |
| **Ручное подключение** | Pair or stream over a LAN or existing tunnel, or start a bundled component manually. Enter the host's IPv4 address with `:24060` for Eclipse's bundled Sunshine, or enter just the address for a host on the standard Sunshine port. |
| **Настройки** | Choose the resolution, frame rate, bitrate, and Sunshine app for your next connection. Choices stay in effect while Eclipse is open. The default profile is 1920×1080 at 60 FPS, automatic bitrate, and Desktop. |

Use the status and **Остановить** action at the bottom of the window to monitor or end the session.

## Sunshine web login

Eclipse creates the local Sunshine login on the first host startup and waits up to 45 seconds for Sunshine to accept connections. Streaming by invitation requires no web account setup. To sign in to the local web interface, open **Ручное подключение → Данные входа Sunshine**. The username is `Eclipse` and the password is generated for this installation. If Sunshine already has a login, use the credentials previously set in Sunshine.

To upgrade, close Eclipse and run the new installer over the existing installation. The installer preserves `Sunshine/eclipse.conf` and the `Sunshine/config` data, including the generated login and pairing records. The web interface can restart the Eclipse-managed Sunshine process. Restarting Sunshine can interrupt playback.

## Test a direct stream

1. On the host, choose **Создать приглашение** on **Главная**. Eclipse starts the bundled Sunshine and prepares the invitation. Choose **Копировать** and send the full code to the guest.
2. On the guest, adjust **Настройки** if needed, then choose **Ввести код приглашения** on **Главная**. Paste the complete code and select the first-pairing option if Moonlight has never paired with this host.
3. For the first connection, confirm pairing completion in Moonlight. Eclipse supplies the PIN, verifies pairing, then starts the selected app. Each Sunshine host keeps its own pairing profile for future invitations.

Keep both Eclipse windows open during the test. Choose **Остановить** or press Esc in Eclipse to end an active session. The [self-contained invitation](operations.md#use-self-contained-direct-invitations) connects the guest directly to a reachable UDP port on the host.

If a connection fails, read the reason in the status area. During a brief interruption, leave both clients open so Eclipse can try to resume the stream. See [diagnostics and recovery](operations.md#diagnose-and-recover-direct-sessions).

Bundled Sunshine uses base port `24060` and its local web interface is at `https://localhost:24061`. A separately installed Sunshine can keep its standard configuration. Physical Windows acceptance testing includes starting an Eclipse stream while the standard Sunshine service is running.

For 4K/60 testing, select 3840×2160 and 60 FPS in **Настройки**. Keep the bitrate within the sustained upload capacity of the host and download capacity of the guest. Use Moonlight's statistics overlay to record actual FPS, network packet loss, and decoder latency. Test hardware encoding and decoding on the intended machines.

The direct helper limits the Moonlight packet size to 1088 bytes and the tunnel MTU to 1200 bytes to leave room for encryption and IP headers. The optional loopback load test drives both UDP bridges at 80 Mbps. Run `ECLIPSE_STREAM_LOAD_TEST=1 go test -v -run TestStreamUDPLoad ./internal/tunnel` from the repository root. It measures packet delivery without encoding, decoding, or a real Internet path.

Upstream binaries and source
- [Sunshine release and source](https://github.com/SunshineStream/Sunshine/releases/tag/v2026.914.233613)
- [Moonlight release and source](https://github.com/moonlight-stream/moonlight-qt/releases/tag/v6.2.0)
- [AmneziaWG release and source](https://github.com/amnezia-vpn/amneziawg-windows-client/releases/tag/3.1.0)


## Build the installer

Run `bash scripts/package-windows.sh` with Go 1.25 or later, curl, unzip, shasum and NSIS. Set `ECLIPSE_MAKENSIS` to an explicit compiler path when it is outside `PATH`. The output is `dist/Eclipse-Setup.exe`. Optionally set `ECLIPSE_WINDOWS_CACHE_DIR` to a directory with the pinned upstream archives. The script verifies their SHA-256 digests before staging.

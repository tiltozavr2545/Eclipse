# Eclipse Windows component test

Run the x64 test EXE on Windows 11. It unpacks Sunshine 2026.914, Moonlight 6.2.0, and the official AmneziaWG 3.1.0 MSI into a new directory under your local app data. It installs no service and does not run the MSI. Open Eclipse.cmd from the directory printed by the EXE.

Choose host on Windows. Set up Sunshine's local web console at https://localhost:47990. Use the Windows PC's reachable LAN address in Eclipse on the Mac. Start pairing on the Mac and enter the PIN in Sunshine, then start Desktop. Use a trusted local network for this component check. The launcher leaves UPnP off. Keep the existing VPN active.

## Connect by invitation on a trusted LAN

1. Keep Sunshine running and open Eclipse.cmd again. Choose **Create invitation on this LAN**, then enter the Windows PC's private IPv4 address.
2. Share the server origin and one-time code printed by Eclipse with the guest. Keep the invitation window open until the guest accepts.
3. On the Mac choose **Ввести код приглашения**. Enter the origin and code, and enable LAN HTTP for this trusted-network test. After accepting the code, use **Сопряжение** when pairing with this host for the first time, then **Подключить**. On a Windows guest choose the pairing or Desktop invitation action in Eclipse.cmd. A Windows guest needs a fresh invitation for a second invitation action.
4. Confirm the PIN in Sunshine on first pairing. Close the test processes after the stream.

This test exchanges the host address over signaling and streams over the existing LAN or peer tunnel. It leaves all VPNs and routes under system control. Internet signaling requires TLS. Automatic tunnel setup and NAT traversal remain separate validation milestones.

Upstream binaries and source
- [Sunshine release and source](https://github.com/SunshineStream/Sunshine/releases/tag/v2026.914.233613)
- [Moonlight release and source](https://github.com/moonlight-stream/moonlight-qt/releases/tag/v6.2.0)
- [AmneziaWG release and source](https://github.com/amnezia-vpn/amneziawg-windows-client/releases/tag/3.1.0)

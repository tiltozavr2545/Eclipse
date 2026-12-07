# Eclipse Windows component test

Run the x64 test EXE on Windows 11. It unpacks Sunshine 2026.914, Moonlight 6.2.0, and the official AmneziaWG 3.1.0 MSI into a new directory under your local app data. It installs no service and does not run the MSI. Open Eclipse.cmd from the directory printed by the EXE.

Choose host on Windows. Set up Sunshine's local web console at https://localhost:47990. Use the Windows PC's reachable LAN address in Eclipse on the Mac. Start pairing on the Mac and enter the PIN in Sunshine, then start Desktop. Use a trusted local network for this component check. The launcher leaves UPnP off. Keep the existing VPN active.

The Mac test is viewer-only. This check uses manual host addresses and pairing. It does not test Eclipse invitations, automatic tunnel setup, or NAT traversal. Confirm the test programs close before starting another run.

Upstream binaries and source
- [Sunshine release and source](https://github.com/SunshineStream/Sunshine/releases/tag/v2026.914.233613)
- [Moonlight release and source](https://github.com/moonlight-stream/moonlight-qt/releases/tag/v6.2.0)
- [AmneziaWG release and source](https://github.com/amnezia-vpn/amneziawg-windows-client/releases/tag/3.1.0)

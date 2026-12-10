# Changelog

## Unreleased

- Keep Windows Sunshine settings, saved login and pairing state through Eclipse updates and reinstallations.
- Open each direct invitation with the correct Moonlight host profile. Import matching pairings from the previous shared profile and keep direct playback discovery on the tunnel.
- Verify pairing before opening a stream and report Moonlight playback failures when it closes its error dialog with a zero exit status.
- Keep Sunshine managed by Eclipse when it restarts from its Windows web interface.
- End a pending invitation with a clear message when its advertised router mapping changes and no other advertised listener remains available.
- Keep automatic host invitations and streams on their original network interface when a VPN changes the default route on Windows or macOS.
- Verify TCP and UDP forwarding when an invitation falls back to a reachable IPv6 endpoint.
- Fix delayed invitation codes on macOS and show them in place of the Create button with a Copy action. Hide the compact Stop button when there is no session to stop.
- Restore media forwarding when Moonlight reconnects after packet loss, keep invitation-mode Sunshine on loopback, and allow Sunshine to shut down normally.
- Renew UPnP port mappings before they expire and include additional public addresses of either family in direct invitations.

- Set up a local Sunshine web login automatically on Windows and macOS, with a unique password available from the manual connection page. Allow up to 45 seconds for Sunshine to become ready.

- Show the failed connection stage and observed cause in both launchers. Keep the direct tunnel open during brief network loss and restart the viewer when the peer responds again.

- Added automatic UDP port mapping through PCP and NAT-PMP alongside UPnP. One direct invitation can carry several addresses, which the guest checks automatically. The guest initiates the tunnel handshake to avoid simultaneous attempts.

- Moved bundled Sunshine to streaming base port `24060` to avoid conflicts with standard Sunshine ports. Direct invitations use the `eclipse2:` format.

- Added a native Windows window with invitation, manual connection and stream settings pages. Windows shortcuts now open the graphical launcher.

- Redesigned the macOS window around invitation hosting and joining, with separate manual connection and stream settings pages and a shared session status.

- Raised the macOS minimum to 14.2 and added separate Intel and Apple Silicon DMGs with Moonlight 6.2.0 and Sunshine 2026.914.233613.

- Consolidated distribution into one Windows x64 installer and one Intel macOS DMG. Both ship hosting and viewing.
- Moved the shared direct tunnel and session helper into the root Go module and aligned stream options across both launchers.

- Added the Eclipse icon to the macOS app and the Windows installer, uninstaller, and shortcuts.

- Added the project brief, architecture, and implementation plan for direct game streaming on Windows.
- Added a guest-side TCP diagnostic for the manual streaming baseline.
- Added manual AmneziaWG configuration templates and a loopback Go signaling prototype for single-use invitations and peer key and endpoint exchange.
- Added a native Intel Monterey development viewer with a private Moonlight bundle and a GitHub Actions packaging workflow.
- Added a Windows x64 component test EXE and bundled the Monterey-targeted AmneziaWG daemon in the Mac viewer preview.
- Added one-time invitations over a reachable LAN or tunnel and a local Intel Monterey test DMG with a self-contained Sunshine host.
- Added a single copy-and-paste invitation line for switching between Mac and Windows.
- Added a Windows installer with Start menu and optional desktop shortcuts and an uninstaller.
- Added single-code invitations in both clients using a host-embedded listener and a direct AmneziaWG tunnel.
- Tuned UDP buffers and video packet size for high-bitrate streaming. The Windows settings offer 60 and 80 Mbps options.

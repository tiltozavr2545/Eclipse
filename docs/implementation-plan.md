# Implementation plan

- [x] Define product scope, connection architecture and the device validation matrix.
- [x] Use the shared direct helper in the Windows and macOS launchers, with host, guest, pairing and stream settings on both platforms.
- [x] Maintain installers for Windows x64, macOS Intel and macOS Apple Silicon and run Go checks from the repository root.
- [x] Cover local invitation exchange, AmneziaWG payload transfer, TCP and UDP forwarding over IPv6, fallback to a reachable IPv6 endpoint, and router mapping behavior with automated tests.
- [x] Give both desktop launchers separate invitation, manual connection and settings pages.
- [x] Use a dedicated streaming port family for bundled Sunshine in direct sessions.
- [x] Add PCP and NAT-PMP mapping and check multiple endpoints from one self-contained invitation.
- [x] Report direct-session failures in both launchers and recover an active stream after brief packet loss on its existing tunnel.
- [x] Initialize the bundled Sunshine web login on first host startup and expose the generated credentials in both manual connection pages.
- [x] Reopen the guest bridge when Moonlight restarts, scope invitation-mode Sunshine to loopback, renew UPnP leases, and retain multiple candidates per address family.
- [x] Scope automatic host invitation and gateway sockets to their source interface on Windows and macOS.
- [x] Preserve Windows Sunshine configuration and login on upgrade, isolate direct Moonlight profiles per host, check the pairing and playback outcomes, and invalidate pending router endpoints when renewal changes them.
- [ ] **Manual streaming baseline.** Use two Windows PCs and a known tunnel path to verify Sunshine, Moonlight, audio and input independently of invitation automation. Follow the [runbook](operations.md#validate-the-first-milestone).
- [ ] **Installer and session lifecycle.** On clean systems, verify installation, initial pairing, repeat connections and removal. Upgrade an existing Windows installation and confirm that its Sunshine settings, login and pairings are preserved. Repeat a Windows host session with a standard Sunshine service running. Restart the bundled Sunshine from its web interface. Check that Sunshine restores the display configuration when stopped, and that normal exit, partial startup and interruption release component processes, ports and router mappings.
- [ ] **Direct connectivity.** Verify invitation-only streaming with two clients on separate networks using public IPv4, PCP, NAT-PMP, UPnP and IPv6. Check fallback when an advertised address is filtered and failure behavior on mobile CGNAT without a reachable host endpoint. Exercise expired invitations, a second guest, and host VPN changes before invitation creation, before guest connection and during playback.
- [ ] **Playback acceptance.** Run the matrix below with invitation creation, connection, display, audio, keyboard, mouse and gamepad. Pair with two different hosts from one guest, alternate their invitations and confirm that the selected host receives the stream. Check the displayed status after closing a pairing or playback error. On macOS, check that the invitation replaces the create button as soon as the host is ready, and that stopping the session clears the code and hides Stop. Interrupt the network briefly and verify that Moonlight restarts when the direct path returns. Also verify the displayed reason when an interruption lasts beyond the recovery window. Record the OS build, component versions, stream settings and peripherals. Track macOS host capabilities against the [bundled Sunshine version](macos-client.md).
- [ ] **Distribution.** Validate both macOS disk images, the Windows installer and their redistribution materials from clean machines.

| Host | Guest |
| --- | --- |
| Windows | Windows |
| Windows | macOS |
| macOS | Windows |
| macOS | macOS |

Use physical Windows PCs and Intel and Apple Silicon Macs on macOS 14.2 or later for acceptance. Check that ordinary traffic continues to use the active VPN during and after a session.

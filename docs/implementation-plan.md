# Implementation plan

- [x] Define product scope, architecture, and validation milestones.
- [ ] **Manual streaming baseline.** Establish AmneziaWG with known endpoints between two Windows PCs. Use the documented configuration templates and TCP diagnostic. Pair Sunshine and Moonlight and verify streaming and input using the [runbook](operations.md).
- [ ] **Windows integration.** Automate start, status, and teardown for the tunnel and streaming components. Verify Moonlight pairing automation and cleanup after partial startup or interruption.
- [ ] **Direct connection experiment.** Verify STUN and UDP hole punching against the actual AmneziaWG transport on separate networks. Require a real handshake and tunneled packet exchange. Run this experiment as soon as the manual baseline is available, alongside component automation.
- [ ] **Invitation flow.** Implement signaling, expiring invitations, endpoint exchange, and direct connection state. Exercise successful setup, timeout, and recovery. The loopback prototype currently handles session creation, one-time redemption, peer public keys, candidate publication, and closure.
- [ ] **Platform parity and packaging.** Implement host and guest on Windows and macOS. Package owned copies of Sunshine, Moonlight, and AmneziaWG in each installer. Find or build a compatible Sunshine version for Intel Monterey. Confirm the components run on a clean machine and keep their settings independent from existing installations.
- [ ] **First release validation.** Verify the matrix below with invitation creation, connection, display, audio, keyboard, mouse, gamepad, and cleanup. Exercise the direct-only failure path and repeat with a separate full-tunnel VPN enabled.

| Host | Guest |
| --- | --- |
| Windows | Windows |
| Windows | macOS |
| macOS | Windows |
| macOS | macOS |

Use physical Windows 10/11 PCs and at least one Intel Monterey Mac for acceptance. Record which OS builds and peripheral types were used. Verify that ordinary traffic continues to use the active VPN during and after an Eclipse session.

# Project brief

Eclipse packages Sunshine, Moonlight, and AmneziaWG into one application per supported architecture on each platform. Windows x64 and macOS 14.2 or later on Intel and Apple Silicon are targets for both hosting and joining a stream. The first release serves one host and one guest. Usability across Russian providers is a test objective. Direct connectivity depends on the participants' networks.

An Eclipse session uses only the two desktop clients. The host client runs the invitation listener. Public signaling, STUN, and relay services are outside the product scope.

## Session flow

1. The host selects Create session and shares the invitation code.
2. The guest selects Connect and enters the code. The invitation carries the host's available UDP endpoints so the guest can choose a reachable path.
3. Both peers check for a direct UDP path and verify the encrypted tunnel using ephemeral keys and the shared invitation secret.
4. The application opens the stream through the tunnel after Sunshine authorizes the Moonlight client. The guest selects resolution, frame rate, and bitrate. The host may enforce a bitrate limit.
5. Eclipse keeps the tunnel open briefly after an interruption and restarts the viewer when the direct path returns. It closes the session and releases its resources on stop or recovery timeout.

The desktop launchers provide dedicated pages for invitations, manual IPv4 connections, and stream settings with working defaults. Each installer includes Sunshine, Moonlight, and AmneziaWG. Eclipse runs its bundled components and owns their session state. Media and input stay on the direct connection. If NAT, CGNAT, UDP filtering, or the active routing prevents direct connectivity, Eclipse reports the failed stage and ends the attempt. Existing VPNs continue to carry ordinary traffic under the system's existing routes and DNS configuration.

## Components

| Area | Planned technology |
| --- | --- |
| Desktop application | Go helper with AppKit on macOS and Win32 on Windows |
| Tunnel | AmneziaWG |
| Streaming | Sunshine and Moonlight |
| Incoming connectivity | Public IPv4 or IPv6, or automatic forwarding via PCP, NAT-PMP, or UPnP |
| Invitations | Embedded UDP listener in the host app |

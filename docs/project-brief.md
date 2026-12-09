# Project brief

Eclipse packages Sunshine, Moonlight, and AmneziaWG into one application per supported architecture on each platform. Windows x64 and macOS 14.2 or later on Intel and Apple Silicon are targets for both hosting and joining a stream. The first release serves one host and one guest. Usability across Russian providers is a test objective. Direct connectivity depends on the participants' networks.

## Session flow

1. The host selects Create session and shares the invitation code.
2. The guest selects Connect and enters the code. The code carries the host endpoint, public key, and a one-time authorization secret. The guest contacts the embedded listener over UDP.
3. Both peers check for a direct UDP path and verify the encrypted tunnel.
4. The application opens the stream through the tunnel after Sunshine authorizes the Moonlight client. The guest selects resolution, frame rate, and bitrate. The host may enforce a bitrate limit.
5. The desktop application closes the session and releases its resources when the local session ends. Recovery after a network interruption is planned.

The desktop launchers provide invitation hosting, joining, and stream settings with working defaults. The macOS app has dedicated pages for invitations, manual IPv4 connections, and stream settings. The Windows console launcher exposes its actions through a menu. Each installer includes Sunshine, Moonlight, and AmneziaWG. Eclipse runs its bundled components and owns their session state. Media and input stay on the direct connection. If NAT, CGNAT, UDP filtering, or the active routing prevents direct connectivity, Eclipse reports the failed stage and ends the attempt. Existing VPNs continue to carry ordinary traffic under the system's existing routes and DNS configuration.

## Components

| Area | Planned technology |
| --- | --- |
| Desktop application | Go helper with AppKit on macOS and a console launcher on Windows |
| Tunnel | AmneziaWG |
| Streaming | Sunshine and Moonlight |
| Incoming connectivity | Public IPv4 or IPv6, local UPnP forwarding |
| Invitations | Embedded UDP listener in the host app |

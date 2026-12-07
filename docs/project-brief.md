# Project brief

Eclipse packages Sunshine, Moonlight, and AmneziaWG into one application per platform. Windows 10/11 and Intel macOS 12 are targets for both hosting and joining a stream. The first release serves one host and one guest. Usability across Russian providers is a test objective. Direct connectivity depends on the participants' networks.

## Session flow

1. The host selects Create session and shares the invitation code.
2. The guest selects Connect and enters the code. The peers exchange public tunnel keys and candidate endpoints through signaling.
3. Both peers check for a direct UDP path and verify the encrypted tunnel.
4. The application opens the stream through the tunnel after Sunshine authorizes the Moonlight client. The guest selects resolution, frame rate, and bitrate. The host may enforce a bitrate limit.
5. The desktop application attempts to restore the direct path after a brief interruption. It closes the session and removes session-owned resources if recovery expires or either participant ends the session.

The first release exposes Create session, Connect, and diagnostics with working defaults. In-app editing of streaming and VPN settings follows in later updates. Each installer includes Sunshine, Moonlight, and AmneziaWG. Eclipse runs its bundled components and owns their session state. Media and input stay on the direct connection. If NAT, CGNAT, UDP filtering, or the active routing prevents direct connectivity, Eclipse reports the failed stage and ends the attempt. Existing VPNs continue to carry ordinary traffic under the system's existing routes and DNS configuration.

## Components

| Area | Planned technology |
| --- | --- |
| Desktop application | C# / .NET |
| Tunnel | AmneziaWG |
| Streaming | Sunshine and Moonlight |
| Connectivity checks | STUN and UDP hole punching |
| Signaling | Go or ASP.NET |
| Signaling persistence | PostgreSQL |

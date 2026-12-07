# Future development

- Choose a signaling implementation and persistence details after the direct connection experiment.
- Pin Windows component builds and check redistribution terms and installation requirements before packaging.
- Measure stream performance and direct connection success across actual Russian provider networks. Record network conditions and negotiated settings.
- Evaluate additional tunnel protocols against the same direct-only routing and session lifecycle requirements.
- Add in-app controls for resolution, frame rate, bitrate, and VPN settings after host and guest flows reach parity.

## macOS distribution

Prepare two macOS DMGs when work starts on the first GitHub Release:

- **Monterey-compatible build.** Keep support for Intel macOS 12 and pin the bundled components to verified Monterey-compatible versions.
- **Current-component build.** Bundle the current stable versions of Sunshine, Moonlight, and AmneziaWG. Verify the supported Mac architectures and minimum macOS version against the bundled binaries, then label the GitHub Release asset accordingly.

Defer implementation of the current-component build until GitHub Release preparation begins. Build and verify both variants in GitHub Actions before publishing them with the release.

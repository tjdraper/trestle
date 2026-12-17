# Checks for TestFlight

What a simulator can't show and has to be tried on a real iPhone or iPad, in a TestFlight build. TestFlight builds are Release builds, so they also answer anything about the Secure Enclave, Face ID, the camera, local network access, and push notifications. Simulators have no Secure Enclave, so they show layouts but can't pair or sign in. The first TestFlight build comes from F1.

Add a check here whenever a slice leaves one, with the slice it came from. Check it off once it's been tried, and note anything that failed in the slice it belongs to.

- [ ] **F1:** The TestFlight build installs on the iPhone and opens, with Trestle's icon on the Home Screen.
- [ ] **F1:** The same on the iPad.
- [ ] **F1:** TestFlight shows the project's version and the build number the release script printed, with no export compliance question.
- [ ] **F1:** With no runners, the dashboard shows No Runners. Add a Runner… pairs with Ivy's runner over Tailscale from a code pasted from Pair a Device on the Mac, and Ivy's sessions show. The same on the iPad.
- [ ] **F1:** After the app is closed and opened again, Ivy's runner is still there and connects, since its keys are in the Secure Enclave and the Keychain.
- [ ] **F1:** The first time Trestle reaches a runner by a LAN address, iOS asks for local network access with Trestle's explanation. Allowing it lets the connection through, and turning it off in Settings › Privacy & Security › Local Network stops it. A Tailscale address never asks.

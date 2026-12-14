# E1. The app and its runners

**Phase E: The Mac app** · Mixed, 1–2 sessions, installed build

References like §4 point to [00-Info.md](00-Info.md).

- **TrestleKit's client** for the protocol, tested against `Protocol/fixtures/`.
- **`trestle` and the Claude adapter inside `Trestle.app`,** both signed. Check in the installed build whether the adapter, a Bun binary, needs the JIT entitlements under the hardened runtime (§5).
- **Registering the runner** as a LaunchAgent with `SMAppService.agent` (§4), with what to do when it isn't approved in Login Items, and removing B1's development plist. Putting `trestle` on the PATH.
- **macOS privacy** (§4): `NSLocalNetworkUsageDescription`, and a step that gets Local Network and Files and Folders approval for the runner and its sessions, attributed to `Trestle.app`.
- **What B1's development install showed on Ivy:**
  - `AssociatedBundleIdentifiers` in the plist didn't credit the unsigned `trestle` binary to the Debug app. The Removable Volumes prompt and the Login Items notice both named “trestle”. Check that the signed binary inside `Trestle.app`, registered with `SMAppService.agent`, shows as Trestle.
  - A process launchd starts can't open files on `/Volumes/ivy-ext-02`, its own binary included, until Removable Volumes is approved. It hangs waiting on the prompt, so with nobody at the computer the runner never starts. The development install puts the binary in `~/Library/Developer/Trestle/` for this reason. The app has to get that approval before any session works in a project there.
- **The local runner,** reached over its Unix socket with no pairing.
- **Other runners:** pairing from a QR code or a pasted code, the list of runners with each one's status, and devices and revoking (C1). Device keys in the Secure Enclave, with their saved form in the keychain under the app's own access group, as Beekeeper keeps them. Opening a pairing window asks for Touch ID or your password (§8), and shows its code as a QR code and as text to copy, since the CLI prints only the text.
- **Connected to every runner at once,** reconnecting when one comes back.
- **Login problems** for each runner's lines, with logging in from the app (§5).
- **Settings:** each runner's listen addresses, lines, whether it may pair with other runners (C2), and attachments' space (B6).

**Done when:** an installed build on Ivy registers the runner, connects to it, pairs with Clu's runner, and shows both with their lines' login state; and a session it starts on Ivy reads a project on `/Volumes/ivy-ext-02` and reaches a host on the LAN.

**What E1 found:**

- The Claude adapter needs `com.apple.security.cs.allow-jit` under the hardened runtime, and nothing else. Without it, it fails at startup with `SharedArrayBuffer is not defined`.
- Signed inside `Trestle.app` and registered with `SMAppService.agent`, the runner's Login Items entry and every privacy prompt it causes, for folders, Removable Volumes, and iCloud Drive, name Trestle. Registering it needed no approval in Login Items on Ivy, only a notice.
- `trestle` lives in `Contents/Helpers`, since in `Contents/MacOS` it would be the same file as the app's own `Trestle` on a volume that ignores case. Its lines live in `Contents/Resources/lines`.
- The runner's Keychain identity key, made by B1's development binary, asked once for the login password from the new binary, and kept Ivy's key so paired devices stayed paired.
- The login shell's PATH can fail to read while an iCloud Drive prompt waits, so the runner now reads it again a minute after a failure.

**Follow-ups:**

- The app reads a pairing code pasted or from a picture of a QR code. Scanning with the camera comes with the iPad and iPhone apps (F2, F3).
- Sessions are started from the CLI for now. The app starts them from E2 on.

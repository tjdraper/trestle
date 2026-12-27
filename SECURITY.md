# Security

## Reporting a vulnerability

Report it privately through [GitHub’s vulnerability reporting](https://github.com/tjdraper/trestle/security/advisories/new), not in a public issue. Include the version, what an attacker needs (network access, a paired device, an account on a runner’s computer), and what they gain.

Fixes go into the next release. Only the latest release is supported.

## The security model

A Trestle runner starts coding agents that run commands on its computer as you. So a device paired with a runner can do what you can do over SSH, and Trestle treats every network it’s on, a VPN like Tailscale included, as the open internet. `Protocol/spec.md` §4, §5, and §12 have the details.

**Connections.** Everything that leaves the computer is TLS 1.3, with no plain mode. A runner listens only on its Unix socket until you choose network addresses for it. Its certificate is self-signed for its identity key, and every device pins that key when it pairs and refuses any other, so a changed key means pairing again, never a warning to click through.

**Devices.** Each device makes its own key when it pairs, and signs in by signing a fresh challenge with it. Without signing in, a runner answers only a health check, a sign-in challenge, and pairing while a pairing window is open, and reads no more of any other request than its envelope. Failed sign-ins and pairing attempts are rate limited per address and per device. Any paired device can list and revoke the others.

**Pairing.** A pairing code carries the runner’s key hash and a one-time token, and expires after about five minutes. There’s no short code to type, since that would mean trusting the network for the key. Opening a pairing window needs you at a device: Touch ID or your password on the Mac, your account password on Linux, for its own runner and for one on another computer, or Face ID, Touch ID, or the passcode on a paired iPhone or iPad. An agent on the runner’s socket can’t open one.

**A person answers.** Permission requests and forms are answered only by a person, in an app’s native interface or at an interactive terminal after a confirmation, and so is switching a session to a more permissive mode. Agents can start, prompt, follow, and cancel sessions through the `trestle` command, but the CLI refuses to answer without a terminal, and the runner refuses a client that says it has no person.

**The local socket.** Clients on the runner’s own computer reach it through a Unix socket only your account can open. Every program running as you can use it, including every agent session, which is how agents use `trestle`. It’s no more than they could already do as you.

**The transcript.** Agent output can carry text from anywhere, such as a web page an agent read. The apps draw it with no raw HTML, under a content security policy that runs no inline script and loads nothing from the network. An image in a reply that points at a URL loads only after you choose to load it or trust its host, and the app fetches it over HTTPS, never the web view. Links open in your browser, and nothing in the transcript can answer a permission request.

**Notifications.** A runner notifies an iPhone or iPad through Apple’s push service, itself, with no other server in between. Apple gets the session’s title, the runner’s name, whether it needs you or finished, and IDs that mean nothing outside your runners, and nothing else from the session. The key it signs in to Apple with comes from your own Apple Developer account. You give it to the runner in the app, over the same socket or TLS connection as everything else. The runner never sends it back, and another runner can’t change it.

**Keys.** Device keys and runners’ identity keys live in the Keychain or the Secure Enclave on Apple devices, the Secret Service in the Linux app, and files only your account can read for the runner and the CLI on Linux. A runner’s push key lives where its identity key does. Logs never hold a key, a token, a pairing code, a prompt, or a path.

## Runners driving each other

A runner can pair with another runner as a device, so a session on one computer can start and follow sessions on another, such as a session on your laptop starting a build on your workstation and getting the result back. This is off until you turn it on for each runner, with `trestle runners allow`, which needs you at a terminal. The laptop and the workstation are the example in the rest of this section.

**What it allows.** Once the laptop’s runner pairs with the workstation’s, every program running as you on the laptop can reach the workstation through the laptop’s runner, without a key of its own. On the workstation, it can list, start, prompt, follow, and cancel sessions, search them, and upload attachments. Since a session runs commands as you, that’s command execution on the workstation, so allow runners only between computers you’d trust with SSH to each other.

**What it doesn’t.** The workstation’s runner knows the laptop’s is a runner from the window it paired through, never from what it says, and refuses it everything that needs a person: answering permission requests and forms, switching a session to a more permissive mode, opening a pairing window, logging a harness in, deleting sessions or attachments, changing settings, and revoking devices. So an agent on the laptop can put the workstation’s sessions to work, but each command they run still meets the workstation’s own permission rules, and anything that asks waits for you.

**Limits.** A runner relays only clients on its own computer, never a paired device, so a phone paired with the workstation can’t reach on through it to the laptop. Each direction is its own pairing, turned on by its own setting. `trestle runners disallow` closes every runner’s connection at once and refuses them until you allow runners again, and revoking a runner in `trestle devices` removes it for good.

## What it doesn’t protect

- **Your account on a runner’s computer.** Anything running as you there can use the runner’s socket, its sessions, and, when it has paired with other runners, theirs.
- **Lines you add.** A line’s agent runs as you, and the runner starts whatever its manifest names. Permission requests come from the agent and its harness, so Trestle can’t stop one that acts without asking. The manifest also decides which modes need a person to switch to. Add only lines you’d run yourself.
- **Agents driving a terminal.** The CLI’s terminal check stops an agent that runs `trestle` as a command, but not one that drives it through a pseudo-terminal and types the confirmation itself.
- **Agents typing into an open TUI.** The TUI asks for Touch ID or your password when it opens and after 15 minutes without a key pressed, but until it locks, a program running as you could type into one left open in tmux. It could change a runner’s settings, but not open a pairing window, which asks for you again each time.
- **Guessing your Linux password.** The Linux app keeps each presence key in your keyring, encrypted with your account password through scrypt. A program running as you that reads your unlocked keyring can try passwords against it as fast as its hardware allows, so a weak password can be found that way.
- **A modified client.** The runner can’t tell that a device’s presence key needs Face ID or Touch ID. Trestle’s own apps keep it in the Secure Enclave behind your presence, or on Linux encrypted with your account password, and a modified client could register an ordinary key when it pairs.

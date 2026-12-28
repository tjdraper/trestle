# C1. TLS and pairing

**Phase C: Reaching runners over the network** · Engine, 2 sessions, needs you

References like §8 point to [00-Info.md](00-Info.md).

Read Hive's plan, §5 and §6 and its G1 slice (`../hive/Plans/HighLevelPlan/`), and `../hive/Plans/initial-brainstorm.md` first. Trestle follows the same design (§8), implemented in Go.

- **The runner's identity key,** in the Keychain on the Mac and a `0600` file on Linux (§8), and a self-signed certificate for it.
- **TLS 1.3 only,** on the addresses chosen in settings, none by default (§8). An address that appears after the runner starts, such as Tailscale's after login, is picked up.
- **Unauthenticated requests** reach only the challenge endpoint, the pairing endpoint while a window is open, and the health check. Everything else is refused before routing, with no more parsed than the JSON-RPC envelope of a small message (`Protocol/spec.md` §4).
- **Pairing:** a pairing window opened from a paired client, a QR code and a long code to paste, single use and expiring in about 5 minutes, carrying the runner's name, addresses, key hash, and a one-time token. No short code (§8).
- **Opening a pairing window needs you there:** LocalAuthentication on the Mac. On Linux, decide how the CLI asks for your account password, such as polkit, and record it in §17.
- **Signing in:** challenge, signature, short-lived session token.
- **The CLI as a device:** `trestle pair <code>` and `trestle runners`, with its key in the Keychain on the Mac and a `0600` file on Linux.
- **Devices:** listing, last seen, and revoking, in the protocol and the CLI.
- **Rate limiting and lockout** per address and per device.
- **Tests for every refusal:** an unauthenticated request to anything else, a replayed signature, an expired or reused pairing code, a pairing window opened without you, and a revoked device.

**Done when:** the CLI on your laptop pairs with Ivy's runner over Tailscale, lists and follows Ivy's sessions, and is refused after you revoke it; and the CLI on Clu pairs with Ivy the same way.

**Decisions (2026-12-12):**

- **The identity key** is P-256, kept as PKCS #8 in the login Keychain on the Mac (a generic password named for the data directory, readable after first unlock on this device only) and in `identity.key`, `0600`, on Linux. The runner refuses to start with a key file other users can read. Its certificate is made again at every start, since clients ignore its dates (`internal/tlsidentity`).
- **The client's pin check** runs in `VerifyConnection`, so a resumed TLS session can't skip it.
- **Listening:** `listenAddresses`, IP addresses or `["all"]`, none by default, and `listenPort`, 4485 by default, since Hive uses 4483 and its development build 4484 on Ivy (`Protocol/spec.md` §6). The runner hears from the system when the computer's addresses change, over netlink on Linux and from SystemConfiguration on a Mac, so Tailscale's address is picked up once it appears. It watches only while the settings name addresses, and tries again every 5 seconds only while listening on one fails, or when it can't watch.
- **Before signing in,** a TLS connection has 30 seconds, messages of 64 KiB, and only §4's methods. Each host can hold 8 such connections, counted from before the handshake. After signing in, 90 seconds without a message closes it, and its token's expiry closes it with `tokenExpired`.
- **Lockout:** 5 failures within 15 minutes, per address (IPv6 by its /64) and per known device, at most 4,096 counters. A wrong pairing token counts. A good token with a bad key or name gets `-32602` without being used up.
- **Devices** are a table in the store. Revoking deletes the row, drops its tokens, and closes its connections after `connection/closing`.
- **On Linux,** the CLI and the Linux app ask for the account password themselves and send it over the Unix socket, and the runner checks it with `unix_chkpwd` (§17). Polkit would need a policy installed as root and a polkit agent, which a headless server lacks.
- **Opening a window** needs `byPerson` at an interactive connection, a listen address, and then Touch ID or the password through LocalAuthentication on the Mac, or a presence key over TLS. Runner pairing (`forRunner`) is refused until C2.

**Session 1 (2026-12-12):** the runner's side is built and tested: the identity, TLS listeners, the gate, signing in, pairing, devices, and rate limits, each refusal with a test over real TLS. Left for session 2:

- The CLI as a device: `trestle pair <code>` and `trestle runners`, its keys in the Keychain on the Mac and a `0600` file on Linux, connecting to whichever address answers, and `--runner` on every command. The Go client needs TLS, signing in, and `auth/token` to reconnect.
- A CLI command to open a pairing window and set the listen addresses, and `trestle devices` with revoking.
- The password presence on Linux (`Protocol/spec.md` §5, §17): the CLI reads the password at an interactive terminal, and the runner checks it with `unix_chkpwd` and rate limits failures. Find `unix_chkpwd`'s path on Arch and Ubuntu, and test it on Clu, including that it refuses a wrong password and that nothing logs it.
- Checking by hand that LocalAuthentication's prompt appears for the runner under launchd, and that the Keychain doesn't prompt after a reinstall with the stable Apple Development signature.
- The done-when checks over Tailscale from the laptop and from Clu.

**Session 2 (2026-12-12):** the CLI is a device, tested end to end over real TLS: pairing by code, `--runner`, devices, revoking, and the refusal afterwards.

- **The Go client** dials every address of a paired runner at once and keeps the first that answers with the pinned key, signs in with a challenge, pings every 30 seconds, and signs in again 5 minutes before its token expires. It remembers `connection/closing`'s reason, so a revoked CLI says so. The CLI signs in afresh for each command, so it doesn't use `auth/token`, which only matters to the apps.
- **CLI commands:** `trestle pair <code>` pairs; `trestle pair` alone opens a window on this computer's runner and waits for a device; `trestle runners [forget <name>]`; `trestle devices [revoke <device>]`; `trestle listen [<address>… | all | none] [--port]`. `--runner <name>` goes before the command. A paired runner is kept in `runners.json` in the data directory, and its device key in the login Keychain on the Mac and `devices/<key hash>.key`, `0600`, on Linux. The CLI opens a window only on its own computer's runner, since it has no presence key. It prints the code as text and no QR code, since another CLI pastes it; showing a QR code is the apps' (E1, G1).
- **The password presence:** the CLI reads the password at the terminal with echo off, and the runner runs `unix_chkpwd <user> nonull` with the password on standard input ending in a NUL, as `pam_unix` does, and no environment. Exit 7 is a wrong password. Wrong passwords count against the rate limit as one address for the whole Unix socket. Arch installs it at `/usr/bin/unix_chkpwd` (and `/usr/sbin`), and Ubuntu and Debian at `/usr/sbin/unix_chkpwd`. On Clu, it refused a wrong password, and the journal had only PAM's own "password check failed for user (tj)".

**Checked by hand on Ivy:** after reinstalling the runner with `Scripts/install-test-build.sh --runner`, it read its identity key from the Keychain without a prompt and started in 33 ms. `trestle pair` made LocalAuthentication's password dialog appear on Ivy's screen for the runner under launchd, naming `trestle` and the runner's reason; unanswered, it closed after a minute and the CLI exited with `needsPerson`. Ivy's runner listens on its Tailscale address, `100.115.153.27:4485`, which Clu reaches.

**The done-when checks (2026-12-14):** with the password typed into Ivy's dialog, Clu and the laptop (Karrin) each paired with Ivy over Tailscale, listed Ivy's sessions, and followed one. Revoking the laptop on Ivy closed its live `follow --live` with "The runner revoked this device", and after revoking, each was refused with "Ivy refused this computer".

On Clu, listening on `100.94.109.87`, `trestle pair` with the right password opened a window, Ivy's CLI paired through it and signed in, and the journal recorded only `presence=password`. The first try hung after the password: the confirmation's reader on standard input took the password's line, so every read of standard input now goes through that one reader, with echo turned off around the password.

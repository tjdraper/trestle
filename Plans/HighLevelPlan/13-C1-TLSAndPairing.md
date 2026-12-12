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
- **Listening:** `listenAddresses`, IP addresses or `["all"]`, none by default, and `listenPort`, 4485 by default, since Hive uses 4483 and its development build 4484 on Ivy (`Protocol/spec.md` §6). The runner checks the computer's addresses every 5 seconds and when the settings change, so Tailscale's address is picked up once it appears.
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

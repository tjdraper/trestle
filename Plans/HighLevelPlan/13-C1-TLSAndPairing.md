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

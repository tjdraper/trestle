# A5. The Trestle protocol

**Phase A: Foundations** · Engine, 1–2 sessions, needs you

References like §7 point to [00-Info.md](00-Info.md).

The spec every client and the runner are built against, written before any of them (§7). Needs you to review it, since every later slice builds on it.

- **Read ACP v1 first:** the [overview](https://agentclientprotocol.com/protocol/overview), session setup, prompt turns, tool calls, permissions, authentication, and extensibility. Then the Claude adapter's README and docs for what it adds, such as reading a stored session (`_session/read`) and cursors.
- **Framing:** length-prefixed JSON messages over the Unix socket and inside TLS (§7). Write down the prefix, the maximum message size, and how signing in fits it (§8).
- **Versioning:** how a client and a runner agree on a version, and what each does when the other is newer.
- **The messages,** for each part §7 lists, with which side sends each, and which carry ACP content passed through unchanged. Logging in from another device (§5) is among them.
- **Messages that need a person** (§8): answers to permission requests and forms, switching to a more permissive mode, and opening a pairing window, with what a client must check before sending each.
- **Positions in a session,** so a client that reconnects asks for what it missed instead of the whole session.
- **Errors:** a short list with codes, including one for each login problem a line can report (§5), and one for a request that needs a person.
- **`Protocol/spec.md`** holds the spec. **`Protocol/fixtures/`** holds example exchanges as JSON, which every client's tests read: a session listed and opened, a streamed reply with tool calls, a permission request answered by one of two devices, a refused answer from a non-interactive client, a login relayed to another device, a reconnect, and an unknown element.

**Done when:** you've reviewed the spec, the fixtures cover every message, and the Go module has a test that reads every fixture.

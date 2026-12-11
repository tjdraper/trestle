# D1. The transcript renderer

**Phase D: The transcript** · UI, 2 sessions

References like §10 point to [00-Info.md](00-Info.md).

Built in `Transcript/` and worked on in a browser first, against the fixtures in `Protocol/fixtures/` and recorded real sessions, before either app embeds it.

- **Choose the libraries** for Markdown and code highlighting. Record the choice in §17.
- **Every element** in §10, each with copy actions, and the plain fallback for unknown elements (§5).
- **Safe content** (§10): Markdown with no raw HTML, every element built as text, a content security policy of `default-src 'self'` with no inline script, and links handed to the app.
- **Streaming:** text appended as it arrives without redrawing what's already there.
- **Long sessions:** only what's on screen is drawn, and a session opens at its end. A benchmark with a session of 5,000 messages, measured in Safari's WebKit and in Chromium on a Mac, against §10's targets.
- **Opening at a message,** for search results (B5).
- **The bridge to the app:** how the app sends content, fonts, colors, light and dark mode, and keyboard commands in, and how the transcript sends copy, link, and scroll events out. It carries no answers to permission requests or forms (§10). Both apps use the same bridge.
- **Looking native:** system fonts, the platform's colors, selection, and context menus passed in by the app (§10).
- **Nothing from the network:** the bundle loads only its own files.

**Done when:** the transcript renders every fixture correctly in light and dark mode; a message holding HTML and script shows them as text and runs nothing; the benchmark meets §10's targets in both engines; and you're happy with how it looks.

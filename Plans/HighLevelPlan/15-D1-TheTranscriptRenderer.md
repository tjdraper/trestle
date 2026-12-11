# D1. The transcript renderer

**Phase D: The transcript** · UI, 2 sessions

References like §10 point to [00-Info.md](00-Info.md).

Built in `Transcript/` and worked on in a browser first, against the fixtures in `Protocol/fixtures/` and recorded real sessions, before either app embeds it.

- **Choose the libraries** for Markdown and code highlighting. Record the choice in §17.
- **Every element** in §10, each with copy actions, and the plain fallback for unknown elements (§5).
- **Safe content** (§10): Markdown with no raw HTML, every element built as text, a content security policy of `default-src 'self'` with no inline script, and links handed to the app.
- **Images:** ACP image content, such as a screenshot a tool read, is drawn inline from the data the session already holds. That needs the content security policy to allow `data:` or `blob:` images, and only those, so D1 changes §10, AGENTS.md, and `Protocol/spec.md` to say so. Find out whether the Claude adapter passes the images from tool results through. A Markdown image in a reply isn't loaded on its own, since a request for a URL from agent output could send data out. It shows its full URL, with "Load image" and "Always load images from <host>". The app fetches it, never the web view, over HTTPS only, following no redirect to another host, and passes it in as it passes ACP images. Trust is for that exact host, kept on the device, and listed in the app's settings to remove. §10 and AGENTS.md change to say a person can load an image this way.
- **Streaming:** text appended as it arrives without redrawing what's already there.
- **Long sessions:** only what's on screen is drawn, and a session opens at its end. A benchmark with a session of 5,000 messages, measured in Safari's WebKit and in Chromium on a Mac, against §10's targets.
- **Opening at a message,** for search results (B5).
- **The bridge to the app:** how the app sends content, fonts, colors, light and dark mode, and keyboard commands in, and how the transcript sends copy, link, and scroll events out. It carries no answers to permission requests or forms (§10). Both apps use the same bridge.
- **Looking native:** system fonts, the platform's colors, selection, and context menus passed in by the app (§10).
- **Nothing from the network:** the bundle loads only its own files.

**Done when:** the transcript renders every fixture correctly in light and dark mode; a message holding HTML and script shows them as text and runs nothing; an ACP image draws inline, a Markdown image makes no request until a person loads it or trusts its host, and the web view itself never makes one; the benchmark meets §10's targets in both engines; and you're happy with how it looks.

# The transcript

The page both apps embed to draw a session (§10 of the plan): `WKWebView` on Apple devices and Qt WebEngine on Linux. `npm run build` bundles it into `build/bundle/`, which the apps load from their own files, under the content security policy `default-src 'self'; img-src blob:`.

## Libraries

- **markdown-it** parses Markdown with raw HTML off. The transcript builds its tokens into elements one by one and never uses its HTML renderer.
- **highlight.js** highlights code, with only the languages registered in `src/highlight.ts`. Its output is built as elements through a custom emitter, never as its HTML string. A block with no language, or over 100,000 characters, stays plain.
- **diff** turns a tool call's old and new text into hunks.

Shiki was measured against highlight.js and lost: about 5× slower to highlight, and 1.4 MB against 51 KB for the same six languages.

## The bridge

Both apps use the same messages. Nothing that answers a permission request or a form crosses the bridge: the transcript draws only the record of them, and the app answers them in its own interface.

### In, from the app

The app calls `window.trestle.receive(message)` with one object at a time, through `evaluateJavaScript` or `runJavaScript`.

| `type` | Fields | What it does |
| --- | --- | --- |
| `events` | `messages: [{method, params}]`, `hold` | Draws the protocol's session notifications as the runner sent them: `session/event`, `session/reset`, `permission/requested`, `permission/resolved`, `form/requested`, and `form/resolved`. Others are ignored. With `hold: true`, applies them without drawing yet. |
| `clear` | `deferred` | Throws away the session, for another session or a full replay after reconnecting. With `deferred: true`, what's on screen stays until the next `events` without `hold` replaces it in the same frame, so a session drawn end first can be swapped for the whole of it. |
| `appearance` | `colorScheme`, `properties` | `light` or `dark`, and CSS custom properties for the platform's fonts and colors, such as `--font-body`, `--font-size`, `--text`, `--background`, `--accent`, and `--content-width`, how wide the conversation runs, or `none` for the whole window. `src/transcript.css` lists them all. Only names starting with `--` are applied. |
| `scrollTo` | `messageId` | Shows the message with that ACP `messageId`, as a search result opens it (`Protocol/spec.md` §8). |
| `scroll` | `to` | `end`, `top`, `pageUp`, or `pageDown`, for the app's keyboard commands. |
| `caughtUp` | | The whole replay has arrived. Answered with `painted` once it's drawn, for timing how long a session takes to open. |
| `trustedImageHosts` | `hosts` | The hosts the person trusts on this device, whose Markdown images load without asking. |
| `imageLoaded` | `requestId`, `data`, `mimeType` | The bytes of an image the transcript asked for, in base64. PNG, JPEG, GIF, and WebP are drawn. |
| `imageFailed` | `requestId`, `message` | The image couldn't be fetched, with a message to show. |
| `runner` | `name`, `imagesTrusted` | The session's runner, named on the button that trusts it, and whether the person trusts it on this device, so image files on it load without asking. |

### Out, to the app

The transcript posts objects to WebKit's `trestle` message handler, or as JSON strings to `window.trestleHost.post`, which the Linux app injects over Qt WebChannel.

| `type` | Fields | What the app does |
| --- | --- | --- |
| `ready` | | Starts sending messages. |
| `copy` | `text` | Writes the text to the clipboard. |
| `openLink` | `url` | Opens an `http`, `https`, or `mailto` link in the person's browser. |
| `loadImage` | `requestId`, `url` | Fetches the image over HTTPS only, following no redirect to another host, and answers with `imageLoaded` or `imageFailed`. A person chose "Load image", or the host is trusted. |
| `trustImageHost` | `host` | Adds the host to the device's trusted image hosts, listed in settings to remove. |
| `loadRunnerImage` | `requestId`, `path` | Reads the image file at `path` from the session's runner with `files/read`, relative to the session's folder unless it's absolute, and answers with `imageLoaded` or `imageFailed`. A person chose "Load image", or the runner is trusted. |
| `trustRunnerImages` | | Adds the session's runner to the device's trusted runners, listed in settings to remove. |
| `fileMenu` | `path`, `x`, `y` | Shows a menu of what to do with the file at `path` on the session's runner, such as Quick Look or Save As…, at that point in the page. The file is read only once the person picks one. |
| `previewImage` | `data`, `mimeType`, `name` | Shows an image the transcript drew larger, such as in Quick Look, from its bytes in base64. A person clicked it, or pressed Return or Space on it. |
| `scrolled` | `atEnd` | Whether the end of the session is in view, such as to show a button that jumps to it. |
| `painted` | | The page has drawn everything that arrived before `caughtUp`. The app ends its measure of opening the session. |

## Working on it

`npm run dev` builds the page and a dev page that plays the app's part, and serves it at http://127.0.0.1:8417/. Its menu switches between a session showing every element, one holding hostile content, one of 5,000 messages, and each fixture in `Protocol/fixtures/`, and between light and dark. `?sample=<name>` and `?scheme=light|dark` pick them from the URL, and `?bench=1` runs the benchmark against §10's targets and shows the results in the bar. `window.dev` has the same measurements for a script driving the page.

`npm test` builds the bundle and drives it through the bridge in happy-dom, with every fixture, hostile content, images, links, copying, and streaming. happy-dom does no layout, so scrolling and the benchmark are checked in real engines.

Safari can be driven with `safaridriver` once it's enabled with `sudo safaridriver --enable`. It refuses a session with a Safari that was already running, so quit Safari first.

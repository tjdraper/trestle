# E8. Files from sessions

**Phase E: The Mac app** · Mixed, 1–2 sessions

References like §9 point to [00-Info.md](00-Info.md).

Files go only one way today: from you to the agent, as attachments (§9). A file the agent writes, such as a build, a report, or a screenshot it saved, stays on the runner's computer, and the transcript shows its path as text. Sessions run on many computers, so this slice lets you preview, open, and save those files from wherever you follow the session, and shows images the agent saved inline, as Amp does.

**The runner, spec and fixtures first:**

- **`files/read`** with `sessionId` and `path`, an absolute file, answers with its `name`, `mimeType`, and `size`, then sends its bytes in chunks the client asks for, as attachments upload them in reverse (spec §11). It reads any file the runner's user can read: a paired device can already run commands through the harness (§8), so this gives it nothing new. A folder, a missing file, or one it can't read is refused with the reason, and the runner logs the refusal and the size, never the path.
- **The client only asks when a person chooses to,** such as clicking Download or Load Image. The transcript's web view never asks for a file itself (§10).

**The app:**

- **Paths in a session become files you can use.** A path in an agent message, a tool call's `locations`, and the file of a diff each show a menu with Quick Look, Open, Save As…, and Show in Finder on this Mac's runner. A file on another computer's runner downloads first, with progress, to a folder of downloads the app clears after a while.
- **Images the agent saved show inline,** for a Markdown image whose URL is a path or `file://` URL on the runner, and an agent message's image path: a placeholder with the path and Load Image, as a Markdown image from the web shows today (D1), and "Always load images from this runner", kept on the device and listed in Settings to remove. The app fetches the bytes with `files/read` and passes them to the transcript as `imageLoaded`, under the same content security policy, so the web view still loads nothing itself.
- **Images the session already holds,** such as ones you attached or a screenshot a tool read, already show inline (D1) and stay as they are.
- **Large files** download in the background, and a download keeps going if its tab closes.

**Later:** the Linux app gets the same with G3, and iPad and iPhone with F2 and F3.

**Done when:** in a real Claude session on Ivy, followed from your laptop, an image the agent saved shows inline after Load Image, a file it wrote opens in Quick Look and saves with Save As…, a large file downloads with progress, and a path that's a folder or missing shows why it can't be read.

**Progress (session 1, 2026-12-16):**

- Done: `files/read` and `files/readChunk` in the spec (§7, error 1031 `fileUnreadable`), fixture 19, the runner's `downloads` package, TrestleKit's `startReading`, `read(_:to:)`, and `readData`, paths in agent text, inline code, `file:` links, tool locations, diffs, and resource links as file elements, runner image placeholders with "Always load images from <runner>" (listed in Settings › Trusted Runners), the native file menu, the downloads bar with progress and refusals, Quick Look, and quarantine on downloaded files.
- Checked in the Debug app on Ivy's own runner: paths draw, Load Image shows a saved image, the menu opens at the click, Quick Look shows a text file, and a missing file says why.
- Checked from the laptop, following a session on Ivy with the new runner installed: an image loads after Load Image, a file opens in Quick Look and saves with Save As…, a large file downloads with progress, and a folder and a missing path say why they can't be read.

# B6. Attachments

**Phase B: The runner** · Engine, 1 session

References like §9 point to [00-Info.md](00-Info.md).

- **Uploading** in the protocol, for every attachment, from every client (§9).
- **Check whether Claude's transcript keeps an image** sent in a prompt, so a reloaded session still shows it. Record the answer in §17 and settle §9's wording.
- **Images and small text files** go into the prompt as ACP's image and embedded-resource content when the harness keeps them, and are saved like other files when it doesn't.
- **Other files** are saved to the session's folder under the data directory, and the prompt carries a link to the saved path.
- **Deleted with their session,** with a setting showing the space they use and an action to clear files older than a date.
- **Browsing a runner's folders** in the protocol, to choose a project folder from another computer (§9).
- **`--attach <file>`** on `trestle new` and `trestle send`.

**Done when:** from the CLI, an image and a CSV attached to a prompt reach Claude, which describes the image and reads the CSV; the image still shows after the session is reloaded; and deleting the session removes whatever Trestle saved.

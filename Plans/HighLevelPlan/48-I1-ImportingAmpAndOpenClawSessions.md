# I1. Importing Amp and OpenClaw sessions

**Phase I: Imports and open source** · Engine, 1 session, needs you

References like §14 point to [00-Info.md](00-Info.md).

- **`trestle import amp`** on Ivy: every thread from `amp threads export`, as JSON, mapped to ACP's content so the transcript draws them (§14). Amp threads belong to your account, so one runner can import them all, or each its own with `--from`.
- **`trestle import openclaw`:** sessions listed with `openclaw sessions --json --limit all --all-agents`. First find where OpenClaw keeps full transcripts, since `export-trajectory` is redacted and size-limited, and record it in §17. If only redacted copies exist, ask you before importing them.
- **Stored by the runner, read only,** shown in the dashboard and search with the rest, and marked as imported.
- **Running an import twice** adds only what's new.
- **Needs you:** running the imports against your real history, on the computers where it lives.

**Done when:** your Amp threads and OpenClaw sessions show in Trestle, open, and are found by search.

**Built (2026-12-26),** in `Runner/internal/imports` and `Runner/internal/sessions/imports.go`, and rehearsed on Ivy with the real history, going into a scratch runner: 226 Amp threads with every image in under 8 minutes, and 16 OpenClaw sessions in 2 seconds. A second run of each found nothing new.

**Decisions:**

- **The CLI reads, the runner keeps.** `trestle import` runs the harness's own command in your shell, turns each session into ACP updates, and sends them over the Unix socket. Only a client on the runner's own computer can import. The runner never runs Amp or OpenClaw.
- **An import is whole or not there.** A session shows once all of it has arrived, and one whose image wouldn't download is tried again by the next import.
- **Images are kept as they were,** so Amp's take about 3.4 GB of the runner's database on Ivy.
- **`--from <computer>`** imports only the threads that ran there, so each runner keeps its own. Ivy also takes Karrin's 4 and the 1 that names no computer. Amp's list doesn't say where a thread ran, so every run exports the ones it leaves out again, without their images.
- **`--map <from>=<to>`** says where another computer's folders are on this one, for importing one computer's threads into another's runner.
- **Archived threads stay archived,** and nothing imported counts as unread.
- **In every client,** an imported session says where it's from in the list, and has a line saying so in place of the prompt box. In the apps, the agent filter lists Amp and OpenClaw.
- **OpenClaw's tool calls aren't in the import,** since OpenClaw never had them (§17). The Claude sessions it ran show in Trestle too, where Claude lists them, so some conversations are there twice.
- **A new dependency,** `github.com/klauspost/compress` (BSD), reads the messages OpenClaw compressed with zstd, which Go's standard library can't.

**Left:** installing a build with this on Ivy and Clu, then `trestle import openclaw` and `trestle import amp --from Ivy --from Karrin --from unknown` on Ivy, and `trestle import amp --from clu-omarchy` on Clu.

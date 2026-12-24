# I1. Importing Amp and OpenClaw sessions

**Phase I: Imports and open source** · Engine, 1 session, needs you

References like §14 point to [00-Info.md](00-Info.md).

- **`trestle import amp`** on Ivy: every thread from `amp threads export`, as JSON, mapped to ACP's content so the transcript draws them (§14). Amp threads belong to your account, so one runner imports them.
- **`trestle import openclaw`:** sessions listed with `openclaw sessions --json --limit all --all-agents`. First find where OpenClaw keeps full transcripts, since `export-trajectory` is redacted and size-limited, and record it in §17. If only redacted copies exist, ask you before importing them.
- **Stored by the runner, read only,** shown in the dashboard and search with the rest, and marked as imported.
- **Running an import twice** adds only what's new.
- **Needs you:** running the imports against your real history, on the computers where it lives.

**Done when:** your Amp threads and OpenClaw sessions show in Trestle, open, and are found by search.

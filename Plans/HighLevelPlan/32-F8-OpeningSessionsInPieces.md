# F8. Opening sessions in pieces

**Interlude: Fixes from use** · Mixed, 2–3 sessions, TestFlight

References like §5 point to [00-Info.md](00-Info.md). It comes before Phase G so the Linux app is built on it.

A session opens by sending its whole transcript, and the app draws nothing until the last of it arrives. This slice sends the newest part first, then the rest in pieces as the app asks for them, leaves images out until they're on screen, and stops one slow device holding up anything else.

**Which clients:** the Mac, iPad, and iPhone apps get all of it here, through the shared transcript, TrestleKit, and the runner. The Linux app gets it as it's built: the transcript's part comes with the shared bundle, and its own C++ client asks for the pieces and images (G1, G3). The CLI keeps asking for whole sessions, since `trestle show` prints all of one.

## What was found

Seen on 2026-12-18 with TestFlight 2026.5 (15), when no session would load on TJ's iPhone, even after a force quit.

- **Measured:** one session was 17.5 MB as JSON, 15 MB of it base64 images, in 2,189 events, 37 of them over 50 kB. Without the images it's about 2.5 MB. The iPhone reached Ivy through a Tailscale relay at about 70 kB/s, with pings of 1 to 2 seconds, which makes that session about four minutes. Ivy's send buffer to the iPhone was full the whole time.
- **The app waits for all of it.** `TranscriptBridge.flush` draws the last turn first, but only once `follower.isCaughtUp`, which is the end of the replay. Until then the session is blank, with no sign that anything is loading.
- **Everything shares one connection,** written in order, so a session opened after a long one waits behind it. A force quit starts the long one again.
- **A slow device holds up the session for everyone.** `conn.writeRaw` in `Runner/internal/socket/server.go` writes to the network at once, and `sendLocked` and `emitLocked` call it through `Notify` while holding the session's lock. So the runner's own handling of that session waits for the slowest follower, and so does every other device following it. The runner's log showed requests waiting until the iPhone disconnected ("couldn't record a session as read … context canceled").
- **Coming back from the background can start it over.** `RunnerLink.checkAfterBackground` reconnects when the runner doesn't answer within 5 seconds, and behind a long replay it can't.
- **A separate race, from reading the code, not reproduced:** `RunnerConnection` hands back a request's answer on one task and notifications on another, with nothing ordering them on the main actor. In `RunnerLink.open`, when the session's events and `session/caughtUp` are handled before `follower.begin`, `begin` throws them away and sets `isCaughtUp` to false, and the session stays blank for good. A small session opened while the app is busy starting is the likeliest to hit it. `session/new` has the same gap: an event that arrives before `startSession` adds the follower is dropped.
- **What this says about F6's fix for empty transcripts** (session 6 there): it covers a page whose web process ended, which is real but wasn't the cause here. Both reports came just after the app was opened from TestFlight.
- **The address:** the app tries every address it has for a runner at once and keeps the first to answer (`NetworkTransport.network`), and Ivy listens on its LAN address as well. The iPhone, on the same LAN, was on the Tailscale one. Either its pairing has no LAN address, or that attempt failed, such as for want of iOS's Local Network permission. Find out which. Tailscale did go direct by itself a few minutes later.

## To settle first

Write the decisions here and in `Protocol/spec.md` before building.

- **How the newest part is asked for.** Suggested: `session/open` takes how much of the end to send, the runner answers with where that starts, and a new request asks for the piece before a position, with a limit in bytes. The app asking for each piece, rather than the runner pushing them, keeps other requests moving between pieces and lets a client that's gone or in a hurry stop.
- **Where a piece can be cut.** The transcript builds items from several events: a message from its chunks, a tool call from its updates, and a subagent from its state. Cutting at the start of a turn keeps most of them whole. A background task or subagent can be updated turns later, and one turn can be huge by itself, so a piece needs a size limit too, and an update whose start hasn't arrived has to wait for it rather than draw as something new.
- **What the app learns from the replay besides the transcript.** `SessionFollower` gets options, context use, commands, the suggested prompt, and waiting permission requests and forms from the events. With only the end sent, the answer to `session/open` has to carry them as they are now. A waiting request must never be missed because it's in a piece not fetched yet.
- **How images are left out.** Suggested: the runner sends an image's type, size in bytes, and pixel size in place of its data, with an ID to ask for it by, and the app asks when it's about to come on screen. The room it takes is known, so nothing jumps. Keep what §10 and AGENTS.md require: images are drawn only from bytes the runner holds, as `blob:` URLs, and never from a URL in the content.
- **Older apps and runners.** `hello` has `features` for this (`Protocol/spec.md` §3), with none defined yet. Without the feature on both sides, a session opens as it does today.
- **Scrolling while pieces arrive above.** `VirtualList` already keeps room above the end and holds its place when heights change. Adding items above has to keep the line being read still, including during a fling on iPhone.
- **Scrolling up past what has loaded.** Suggested: the scroll stops at a loading row above the oldest loaded item, never in blank room kept for what's missing, as `VirtualList`'s reserve would leave on a slow link. The next piece is asked for before the person gets there, ahead of background loading, and goes in above without moving the line being read.
- **What needs the whole session:** jumping to a search result or to the top, and copying. Suggested for a jump: fetch that part directly, show the loading sign until it arrives, and fill the gap afterwards, which means the list can hold a gap in its middle. Decide what copying does until the rest arrives.

## The work

- **The race,** first and alone, since it's small and ships in any build: the answer to `session/open` reaches the follower in its place among the notifications. Test it with the answer and the whole replay arriving together.
- **Writing to a device never waits under a session's lock.** Each connection gets a queue with a limit in bytes. A device that falls behind the limit stops being sent a session's events and catches up from its last position, rather than holding memory or anyone else up.
- **The newest part first, then the rest in pieces,** in the runner, TrestleKit, the follower, and the transcript. The last replies show as soon as they arrive, and the earlier pieces load by themselves afterwards, the nearest first, and sooner when a person scrolls up to them.
- **Images when they come on screen.**
- **A loading sign** in place of a blank session, and one at the top while earlier pieces load.
- **A check that doesn't give up on a slow link:** coming back from the background, anything arriving counts as an answer.
- **The address** question above.
- **The runner's log** says how long a session took to send, how many bytes, and how many pieces, never its content, so this can be read from the log next time.

Try it on a slow link, not only on the LAN: 70 kB/s with 1 to 2 seconds of delay, as measured. A throttling proxy on the loopback address in front of a scratch runner repeats it in tests and by hand. Test touch and scrolling in WebKit on the simulator (`build/chunk-trial/`, when it's still there), since happy-dom has neither.

**Done when:** at 70 kB/s, the end of a 17 MB session is on the iPhone's screen within about 3 seconds of the answer, and a second session opens while the first is still loading. The same session on the Mac never waits for the iPhone. A session of 5,000 messages still meets §10's targets on the LAN. An app and a runner without the change still work with ones that have it. Both runners, a Mac release, and a TestFlight build carry it.

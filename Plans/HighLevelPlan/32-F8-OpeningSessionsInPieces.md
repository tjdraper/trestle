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

- **The same session measured again, without image data:** 2.8 MB in 2,865 events and 70 turns. Half its turns are under 5 kB and the biggest is 686 kB, about 10 seconds at 70 kB/s, so a piece can't always be a whole turn. The last 64 kB is 182 events, and the biggest single event is 30 kB. No tool call or background task was updated in a later turn than it started in.

## To settle first

All settled on 2026-12-18. The messages are in `Protocol/spec.md` §9, In pieces.

- **How the newest part is asked for.** Decided 2026-12-18: `session/open` says how many bytes of the end to send, and its answer says where that starts, or that it's the whole session. A new request, `session/earlier`, takes that position and a size, and answers with the events just before it and where they start. The app picks the sizes, 64 kB to open and 128 kB for each earlier piece, and the runner caps them at 1 MB. The app asks for one piece at a time, so a prompt or another session waits behind one piece at most, about 2 seconds at 70 kB/s. That makes loading all of a long session slower on a link with a long delay, which TJ chose over making anything else wait.
- **Where a piece can be cut.** Anywhere but inside a message, which a piece always holds whole. A tool call, subagent, compaction, or plan can start in one piece and be updated in a later one, since a turn can be far bigger than a piece. The transcript keeps an update whose start hasn't loaded out of sight, and applies it once the start arrives.
- **What the app learns from the replay besides the transcript.** The answer to `session/open` carries `standing`: the latest commands, context use, and suggested prompt, and every permission request and form still waiting, when they come before the part sent. Modes and options are in `acp` already. So a waiting request shows at once, wherever it is in the session.
- **How images are left out.** Decided 2026-12-18: the runner sends an image's type, size in bytes, and pixel size in place of its data, with an ID to ask for it by. The app asks for it a little before it comes on screen, and never for one nobody scrolls to, so opening a session doesn't download its images, such as over cellular. Until it arrives, a box of the same size with a loading sign holds its place, so nothing jumps. What §10 and AGENTS.md require stays: images are drawn only from bytes the runner holds, as `blob:` URLs, and never from a URL in the content.
- **Older apps and runners.** The feature is `pieces`, listed in `hello` by both. Without it on either side, a session opens as it did, with the images in it.
- **Scrolling while pieces arrive above.** `VirtualList` already keeps room above the end and holds its place when heights change. Adding items above has to keep the line being read still, including during a fling on iPhone.
- **Scrolling up past what has loaded.** Decided 2026-12-18: the scroll stops at a loading row above the oldest loaded item, never in blank room kept for what's missing, so the scroll bar covers only what has loaded. The next piece is asked for before the person gets there, ahead of background loading, and goes in above without moving the line being read. TJ saw merit in a scroll bar for the whole session too, so see how this feels in use.
- **What needs the whole session.** Decided 2026-12-18: jumping to a search result or to the top fetches that part directly and shows the loading sign until it arrives. The history between it and the newest part fills in afterwards, so the list can hold a gap in its middle, with a loading row where it is. It holds one gap at most: a jump to another place not loaded drops the part from the jump before. Copying needs nothing: there's no copying a whole session, only a message or an element, and a piece never holds part of a message.

## Where it stands

- **Done on 2026-12-18:** the decisions, the spec, fixture 23, the race, and the runner's side of all of it: the outbox in front of each connection (`socket/outbox.go`), followers that fall behind and catch up (`sessions/following.go`), pieces (`sessions/pieces.go`), images (`sessions/images.go`), and the log. It's in no installed runner yet.
- **Measured with the 17.5 MB session** at 70 kB/s with 1.5 seconds of delay, by `socket/slowlink_test.go`, which takes a real session from `TRESTLE_MEASURE_SESSION`: the end arrived 1.2 seconds after the answer, a second session opened behind one piece in 3.8 seconds, and the rest came in 21 pieces, done after 78 seconds. While an older client was still being sent all of it, a local client got the whole session in 80 ms.
- **Left:** everything in TrestleKit, the apps, and the transcript, and the address question. The apps don't list `pieces` yet, so they open sessions as before.

## The work

- **The race,** first and alone, since it's small and ships in any build: the answer to `session/open` reaches the follower in its place among the notifications. Test it with the answer and the whole replay arriving together. Done on 2026-12-18: the app's tests reproduced it, for opening a session and for starting one. `RunnerConnection` now also puts those two answers in the notification stream, and the follower begins from there.
- **Writing to a device never waits under a session's lock.** Done. Each connection gets a queue with a limit in bytes. A device that falls behind the limit stops being sent a session's events and catches up from its last position, or starts again from the end with `session/reset` when it missed too much, rather than holding memory or anyone else up.
- **The newest part first, then the rest in pieces,** in the runner, TrestleKit, the follower, and the transcript. The last replies show as soon as they arrive, and the earlier pieces load by themselves afterwards, the nearest first, and sooner when a person scrolls up to them.
- **Images when they come on screen.**
- **A loading sign** in place of a blank session, and one at the top while earlier pieces load.
- **A check that doesn't give up on a slow link:** coming back from the background, anything arriving counts as an answer.
- **The address** question above.
- **The runner's log,** done, says how long a session took to send, how many bytes, and how many pieces, never its content, so this can be read from the log next time.

Try it on a slow link, not only on the LAN: 70 kB/s with 1 to 2 seconds of delay, as measured. A throttling proxy on the loopback address in front of a scratch runner repeats it in tests and by hand. Test touch and scrolling in WebKit on the simulator (`build/chunk-trial/`, when it's still there), since happy-dom has neither.

**Done when:** at 70 kB/s, the end of a 17 MB session is on the iPhone's screen within about 3 seconds of the answer, and a second session opens while the first is still loading. The same session on the Mac never waits for the iPhone. A session of 5,000 messages still meets §10's targets on the LAN. An app and a runner without the change still work with ones that have it. Both runners, a Mac release, and a TestFlight build carry it.

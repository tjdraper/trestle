# Trestle

Trestle is a native front-end for coding agents.

This started life on the Mac—I love well-made, well-designed, Mac-assed Mac apps, and I believe that’s what I’ve built here. I also wanted to be able to easily run Claude Code on my designated AI workstations (I use a Mac Mini and a custom-built PC running Omarchy) from any of my other devices.

And because I’ve been dabbling with Omarchy, I also ported the app to Linux.

Trestle doesn’t run an agent of its own. It drives an existing harness, such as Claude Code, with that harness’s own login, settings, and tools, and lets you follow its sessions from any of your devices.

At this time, Claude Code support is what’s bundled, as it’s what I use for now. That will certainly change at some point in the future, and in the meantime, you’re welcome to write and submit a PR for your favorite coding agent.

- **The runner** stays on in the background on a Mac or a Linux computer. It runs any number of sessions at once which are controlled through the app.
- **The app** runs natively on macOS, Linux, iPad, and iPhone. It connects automatically with the runner on the computer it’s installed on and pairs with runners on other computers over your local network or a VPN such as Tailscale.
- **The `trestle` command** does what the app does from a terminal in a full TUI.
- **Lines** connect Trestle to a harness. It comes with one for Claude Code, and [anyone can write another](docs/writing-a-line.md).

I don’t run any servers for Trestle, and nothing about your sessions comes to me. Your devices talk straight to your runners over TLS with no go-between.

Here’s a peek at what it looks like on the Mac and iPhone:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/mac-session-dark.png">
  <img src="docs/images/mac-session-light.png" alt="A session on the Mac, with a diff, a test run, and the agent’s reply">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/mac-dashboard-dark.png">
  <img src="docs/images/mac-dashboard-light.png" alt="The list of sessions on the Mac, across two computers">
</picture>

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/iphone-session-dark.png">
  <img src="docs/images/iphone-session-light.png" alt="The same session on iPhone, with a reply being typed" width="300">
</picture>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/iphone-dashboard-dark.png">
  <img src="docs/images/iphone-dashboard-light.png" alt="The list of sessions on iPhone" width="300">
</picture>
</p>

## What you need

- **[Claude Code](https://code.claude.com/docs/en/setup)** 2.1.328 or later on each computer that runs sessions.
- **Mac:** macOS 26 or later, on Apple silicon or Intel.
- **Linux:** systemd, on x86_64 or arm64. The app also needs a desktop with a keyring that speaks the Secret Service, such as GNOME Keyring or KWallet. The AppImage runs on Ubuntu 22.04 and anything newer on x86_64, and on Ubuntu 24.04, Debian 13, and anything newer on arm64.
- **iPhone and iPad:** iOS/iPadOS 26 or later. There’s no published build, so you [build that app yourself](#iphone-and-ipad).

## Installing on a Mac

1. Download `Trestle-<version>.zip` from the [latest release](https://github.com/tjdraper/trestle/releases/latest), unzip it, move Trestle to Applications, and open it.
2. In the Welcome window, choose **Turn On** to run the runner at login. If macOS asks, turn Trestle on under System Settings › General › Login Items.
3. The next step checks Claude Code, and helps you install, update, or log in to it.
4. Install the `trestle` command from the same window if you want it. It goes in `/usr/local/bin`.
5. Choose **Start a Session**, pick a folder, and write a prompt.

### Privacy approvals

macOS asks before a program uses certain places, and the sessions Trestle runs ask as Trestle. Someone has to be at the Mac to answer, so get these out of the way before you use it from elsewhere:

- **Folders.** Documents, Desktop, Downloads, and external drives each need approving once. In **Settings**, choose your Mac and then **Check Access** to be asked for all of them now. Until a folder is approved, a session working in it waits on a prompt.
- **Local Network.** macOS asks the first time Trestle reaches your local network. Tailscale addresses don’t need it.
- **Your shell’s settings.** The runner reads your PATH from your login shell. If your shell’s settings are in iCloud Drive or another protected folder, macOS asks about that too, and Trestle can’t find Claude Code until you allow it.

They’re all in System Settings › Privacy & Security, under **Trestle**.

## Installing on Linux

### The app

**On Arch,** with `base-devel` installed, make the package from this repository’s `PKGBUILD`, which holds the latest release’s build:

```sh
mkdir trestle-package
cd trestle-package
curl -fLO https://raw.githubusercontent.com/tjdraper/trestle/main/Linux/packaging/arch/PKGBUILD
makepkg --syncdeps --install
```

Then open Trestle from your launcher. For a new version, run the last two commands again.

**On anything else,** download `Trestle-<version>-<architecture>.AppImage` from the [latest release](https://github.com/tjdraper/trestle/releases/latest), and run it:

```sh
chmod +x Trestle-*.AppImage
./Trestle-*.AppImage
```

It updates itself, from **Help › Check for Updates…**. On Ubuntu 23.10 and later, it shows how to turn on the rest of the sandbox that sessions are drawn in.

Either way, the Welcome window turns on the runner, checks Claude Code, and starts your first session. The runner starts with the computer, before anyone logs in.

### Only the runner

For a server, or any computer you only want to run sessions on, the runner’s tarball holds just `trestle` and its lines. Download `trestle-runner-<version>-<architecture>.tar.gz` from the [latest release](https://github.com/tjdraper/trestle/releases/latest), then put it somewhere lasting, since the runner starts from there:

```sh
mkdir -p ~/.local/lib/trestle ~/.local/bin
tar -xzf trestle-runner-*.tar.gz --strip-components=1 -C ~/.local/lib/trestle
ln -s ~/.local/lib/trestle/trestle ~/.local/bin/trestle
```

With `~/.local/bin` on your PATH:

```sh
trestle runner install
trestle status
trestle login
```

`trestle runner install` runs it at boot, as you, and `trestle runner uninstall` takes that away. `trestle status` says whether it found Claude Code, and `trestle login` logs Claude Code in when it needs it. `trestle update` updates the runner.

## Pairing

The app connects to the runner on its own computer automatically. To use a runner on another computer, or from an iPhone or iPad, you must pair it.

**A paired device can run commands on that computer through its sessions, as SSH can.** Pair only devices you’d trust with that.

### 1. Give the runner an address

A runner answers only its own computer until you choose addresses for it. In **Settings**, choose the runner, and under **Network** enter the computer’s network addresses you want it to respond to requests on (like a Tailscale address, a local network address, or both). This can also be done in a terminal:

```sh
trestle listen 100.64.0.2 192.168.1.4
```

Name every address it should serve, since the list replaces the last one. `trestle listen all` serves every address the computer has, including on networks it joins later. Do this before pairing, since a pairing code carries the addresses the runner has at that moment.

**A firewall** that drops incoming connections, such as ufw on many Linux systems, drops these too. Allow the runner’s port, 4485 unless you changed it, from your local network:

```sh
sudo ufw allow in on <interface> from <your network, such as 192.168.1.0/24> to any port 4485 proto tcp comment trestle
```

Tailscale’s own rules let its traffic through ufw, so a Tailscale address needs no rule.

### 2. Open a pairing window

On the runner’s computer, or on a device that’s already paired with it, choose the runner in **Settings**, then **Pair a Device…** and **Open Pairing Window**. Or run `trestle pair` in a terminal on the runner’s computer. Either asks for Touch ID or your password, then shows a code that works once and expires after about five minutes.

### 3. Use the code

On the new device, open **Settings**, add a runner, and paste the code. Between a Mac and an iPhone signed in to the same Apple Account, copying on one and pasting on the other works. Or read the QR code from a picture of it.

The devices paired with a runner are listed in its settings, where you can revoke any of them at once. `trestle devices` lists them too.

The terminal interface shares the pairings of the app on the same computer. The `trestle` commands have their own, made with `trestle pair <code>`, since agents run them. After that, every command takes `--runner <name>`, such as `trestle --runner ivy sessions`.

## A few random bits

- **Notifications** on a Mac or Linux come from the app while it’s open. On an iPhone or iPad they come from the runner, through Apple’s push service, with a key from your own developer account (which you must set up if you want notifications on your iOS devices).
- **Your Amp and OpenClaw history** can come along if you’ve previously used those services. `trestle import amp` and `trestle import openclaw` copy it into this computer’s runner, to read and search.

`trestle help` lists every command.

## Sessions that work across computers

A session can start, follow, and hear back from a session on another of your computers, through its own computer’s runner, without SSH or a key of its own. Sessions Trestle starts in Claude Code already know how, so you can just ask for it, such as “have a session on Ivy build the ARM release and report back”.

First, pair the two runners. In these examples, a session on a computer named Clu drives sessions on a computer named Ivy. In a terminal on Ivy:

```sh
trestle runners allow
trestle pair --for-runner
```

Then, on Clu, with the code that prints:

```sh
trestle pair --as-runner <code>
```

For reports to come back, pair them the other way round too. `trestle runners` lists what’s paired, and `trestle runners disallow` stops other runners from driving this one.

What an agent does, which you can do yourself:

1. **Learn where it is.** `trestle self` prints this session’s runner and ID, such as `Clu` and `claude:4f9d2c1e-…`.
2. **Start the session, and say how to report back.** It prints the new session’s ID:

   ```sh
   trestle --runner ivy new --cwd ~/git/project "Build the arm64 release. When you're done, send your result back with: trestle --runner clu send claude:4f9d2c1e-… '<your result>'"
   ```

3. **Follow it** until its turn ends with `trestle --runner ivy follow <id>`, or read it later with `trestle --runner ivy show <id>`.
4. **The report arrives as a prompt.** If the first session is in the middle of a turn, the report waits for it to end.

`trestle search --all <words>` searches every runner at once.

A session acting on another runner can start, prompt, follow, and cancel sessions there. It can’t answer a permission request, switch a session to a more permissive mode, delete a session, or change that runner’s settings or devices. Those need you. [SECURITY.md](SECURITY.md#runners-driving-each-other) says what pairing runners allows.

## Building it yourself

Every build needs [Go](https://go.dev) and [Node](https://nodejs.org) 22.18 or later. The first build downloads its packages and the pinned Claude adapter.

### The Mac app

You need Xcode 27.2, the version Trestle is developed with, and an Apple Developer account.

1. Install what the build uses: `brew install go node`.
2. Copy `Apple/Configuration/Signing.template.xcconfig` to `Apple/Configuration/Signing.local.xcconfig`, which git ignores, and fill in your team ID and a bundle ID prefix, such as `com.example`. Leave the update settings empty, and your copy never updates itself to someone else’s build.
3. Open `Apple/Trestle.xcodeproj` once. Xcode asks you to trust the SwiftLint plugin, and nothing builds until you have.
4. Run `Scripts/install-test-build.sh --mac-installed`. It builds Trestle, installs it in `/Applications`, and opens it.

That needs a Developer ID certificate, which takes a paid account, since macOS only registers the runner and remembers its approvals properly for an installed, signed copy. `Scripts/install-test-build.sh --mac` builds and opens a separate **Trestle (Debug)** from the working tree, for trying changes to the app. It leaves the installed runner alone.

### iPhone and iPad

There are no published builds for iPhone or iPad. Getting the app through the App Store would also mean running a server to send everyone’s notifications, which I have no interest in doing, so if you want the iOS/iPadOS app, you have to build it and install it yourself and provide your own push key. It pairs with any runner, including one from the published builds.

After steps 1 to 3 above, choose your device in Xcode and run the **Trestle** scheme. How long that lasts depends on your account:

- **With a paid account,** a build run from Xcode lasts up to a year, and a TestFlight build 90 days. `Scripts/release.sh --testflight` makes one from the working tree, after the setup in [Scripts/README.md](Scripts/README.md#one-time-setup). Trestle warns you before a TestFlight build expires.
- **With a free account,** it stops opening after 7 days, and running it from Xcode again renews it. Free accounts can’t use push notifications, so remove `aps-environment` from `Apple/Configuration/Trestle-iOS.entitlements` first.

For notifications, [make a push key](Scripts/README.md#push-notifications-key) in your developer account and give it to each runner in **Settings**.

### Linux

The runner and the `trestle` command, installed to run at boot:

```sh
Scripts/install-test-build.sh --runner
```

The app needs Qt 6, Qt WebEngine, and the other packages [Linux/AGENTS.md](Linux/AGENTS.md#building) lists. `Linux/bin/run` builds and starts it, and on Arch, `Linux/bin/install` builds and installs a package of it.

### Working on Trestle

`Scripts/build-and-test.sh` builds, lints, and tests everything the computer it runs on can, and fails on any warning. It also needs `golangci-lint`, and on Linux what [Linux/AGENTS.md](Linux/AGENTS.md#building) lists. Turn on the hook that checks it has passed with `git config core.hooksPath Scripts/hooks`.

[AGENTS.md](AGENTS.md) has the rules the code follows, [Architecture/README.md](Architecture/README.md) says where things live, and [Protocol/spec.md](Protocol/spec.md) describes how apps and runners talk.

## Security

Trestle treats every network as the open internet, and only a person can answer a permission request or open a pairing window. [SECURITY.md](SECURITY.md) describes how it’s protected, what it doesn’t protect, and how to report a vulnerability.

## License

Trestle is under the [MIT License](LICENSE).

It includes [claude-agent-acp](https://github.com/agentclientprotocol/claude-agent-acp), unmodified, as a separate program under the Apache License 2.0. Claude Code itself isn’t included.

The licenses of everything else it includes come with each copy. The Mac app shows them in its About panel, and `trestle licenses` prints the command’s. The Linux app’s are in `/usr/share/licenses/trestle/` in the Arch package, and in `usr/share/trestle/` inside the AppImage.

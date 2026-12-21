# G1. The Linux app and its runners

**Phase G: The Linux app** · Mixed, 1–2 sessions

References like §8 point to [00-Info.md](00-Info.md). Done on Clu.

The Mac app is the specification, as it is for Locus Git Gui's Linux port.

- **The protocol client in C++,** tested against `Protocol/fixtures/`.
- **The local runner, other runners, pairing, devices, and settings,** as E1 has them, with device keys in the Secret Service (§8) and your account password asked before opening a pairing window, as C1 decided.
- **Login problems** for each runner's lines, with logging in from the app (§5).
- **The first run,** as E7 has it on the Mac, with the runner turned on by `trestle runner install` (B1) in place of Login Items.
- **The Omarchy theme,** followed live, as Locus Git Gui does.

**Done when:** the Linux app on Clu connects to Clu's runner, pairs with Ivy's, and shows both with their lines' login state.

**Session 1 (2026-12-19):** built and tested on Clu, where the app connects to Clu's runner, paired with Ivy's, and shows both with their lines' login state. Checked by hand: pairing with Ivy, with its key kept in the real keyring, and opening a pairing window on Ivy from Clu.

**Decisions:**

- **Device keys** are P-256 software keys from OpenSSL, since Linux has no Secure Enclave. Every pairing is in one Secret Service item, "Paired runners", holding each runner's address, pin, device ID, and keys, so the pin isn't in a file another program could change. With no keyring, or one that can't be read, the app refuses to pair before using the code, and never writes over what it couldn't read.
- **The presence key,** which opens pairing windows on runners on other computers, is encrypted with the account password, since nothing on Linux asks a person before a key signs. Pairing asks for the password, checks it with `unix_chkpwd`, and seals the key with scrypt (128 MiB a guess) and AES-GCM. Opening a window asks for it again, and decrypting the key is the check. The password never goes to another computer. Changing it means pairing again. A program that reads the unlocked keyring can guess at the password offline, which `SECURITY.md` says. A key in the TPM would stop that, but most distributions let only root or a group use it.
- **A runner paired before the app had presence keys** has to be paired again to open windows on it, since a runner takes a presence key only while pairing. Pairing again revokes the device it replaces.
- **The address race** is the Mac's, with 10 seconds in all rather than 60, since Linux has no Local Network prompt to wait for.
- **The runner's service** is read with `systemctl --user show`. Turn On runs `trestle runner install` from beside the app or the PATH, and never over a runner that's already running, since installing restarts it.
- **QR codes** are drawn and read with ZXing, in place of Core Image and Vision.
- **The app opens to the runners' window,** which becomes Settings once G2 adds the dashboard.

**Left for later slices:** the first run's Start a Session step (G3), the APNs key and build expiry settings (G5), one running copy of the app (G2), and where `trestle` sits in each package (G6).

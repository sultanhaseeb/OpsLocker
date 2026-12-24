# OpsLocker

[![CI](https://github.com/sultanhaseeb/OpsLocker/actions/workflows/ci.yml/badge.svg)](https://github.com/sultanhaseeb/OpsLocker/actions/workflows/ci.yml)
[![Licence: Apache 2.0](https://img.shields.io/badge/licence-Apache_2.0-blue)](LICENSE)

Keep your servers, SSH keys and logins in one encrypted file on your laptop, and
connect with one click. There is no account, no server and no cloud.

![The OpsLocker window with servers and logins grouped by project, and tags to filter them](docs/screenshot.png)

- **Servers:** save the address, username, PEM key or password. Click
  Connect to open an SSH terminal inside the app.
- **Logins:** save the web address, username and password. Click to open the
  site, or copy the password.
- **Variables:** save a name and a value, such as an API key. Click to copy the value.
- **Projects and environments:** group by project, and label items with your own
  environments. You start with Prod. A terminal in a red environment has a red line.
- **Tags:** add as many as you like, such as a region or a tool, and filter by them
  together with the project and environment.
- **Tasks:** write down what to do and when, such as "Start the VM" on Monday at
  09:00. OpsLocker reminds you before the time, and again every few minutes until
  you mark it as done.
- **Profiles:** keep work and personal apart. Each profile has its own vault,
  master password and environments.

## Install

Download the file for your system from the [Releases page](https://github.com/sultanhaseeb/OpsLocker/releases):

| System | File |
| --- | --- |
| macOS 13 or later | `.dmg` |
| Windows 10 or 11 | `.exe` |
| Ubuntu 24.04, Debian 13 or later | `.deb` |

The downloads are not signed yet, so macOS and Windows warn you the first time.
Check the file first. This confirms that GitHub built it from this repository:

```sh
gh attestation verify <file> --repo sultanhaseeb/OpsLocker
```

You can also compare it with `SHA256SUMS.txt` on the release. Then:

- **macOS:** open the app once, then go to System Settings, Privacy & Security, and
  choose Open Anyway.
- **Windows:** choose More info, then Run anyway.
- **Linux:** `sudo apt install ./opslocker_*.deb`

## Build it yourself

```sh
git clone https://github.com/sultanhaseeb/OpsLocker.git
cd OpsLocker
```

You need Go 1.26 or later and Node 22 or later. Macs also need Xcode's command
line tools (`xcode-select --install`), and Linux needs `libgtk-4-dev` and
`libwebkitgtk-6.0-dev`.

```sh
make run    # build and start
make test   # all tests; the SSH tests use a local sshd when there is one
make mac    # or: make linux, make windows
```


## Security

**How the file is protected**

- Argon2id (256 MiB, 3 passes) turns your master password into a key. That key
  unwraps a random data key, and XChaCha20-Poly1305 encrypts everything with it,
  including names and addresses.
- Passwords and private keys are encrypted a second time inside the vault, and
  opened only when you use them.
- On a Mac, you can unlock with Touch ID, without a click. The Secure Enclave chip
  holds a key that works only after a fingerprint match, and that key unwraps the vault. The master
  password is not stored. If a fingerprint is added or removed, you need the
  password again.
- OpsLocker can ask for your fingerprint or master password each time before it shows
  or copies a password, and before it connects in environments you choose, such as
  Prod. So a program that can only click in the window can't use those secrets. This
  turns on with Touch ID, and you can change it in Settings.
- Saved private keys are never written to disk as plain text. SSH runs inside
  the app.
- The vault locks when you are idle, when the laptop sleeps and, on a Mac, when
  the screen locks. Copied passwords are cleared from the clipboard.
- You confirm each server's fingerprint once. If it changes, OpsLocker stops
  before it sends your login.
- The window is blocked from loading anything from the internet.

- One profile's password does not open another. Unlocking a different profile closes
  the terminals of the one before.

**What this protects you from:** a stolen or lost laptop, a leaked backup, and
someone who uses your laptop while the vault is locked.

**What it can't protect you from:** malware that is already running on your
laptop. It can record your master password as you type, or read the app's memory
while the vault is unlocked. No password manager can prevent that. For your most
important servers, use short-lived credentials or a hardware key as well.

**Know this too**

- Nobody can recover a forgotten master password.
- Profile names are not encrypted, because the lock screen shows them.
- After you import a PEM file, the original is still on your disk. Test the
  connection, then delete it.
- Reminders say what a task is only while its vault is unlocked. While it is locked,
  they say only that there is one. On a Mac they also come when the app is closed: when
  you quit, macOS gets the times of the next reminders, and not what they are about.
  On Windows, reminders show inside the app.
- In an environment that does not ask, anything that can click in the unlocked window
  can connect to its servers and use the terminal. The same goes for a terminal that
  is already open. Lock OpsLocker before you let an AI agent control your screen.
- Open terminals keep running while the vault is locked. They are hidden and take
  no input.
- Old backups still open with the master password they were made with.

This code has not had an independent security review. To report a problem, see
[SECURITY.md](SECURITY.md).

## Where things are

| Path | What it is |
| --- | --- |
| `internal/vault` | Encryption and the vault file |
| `internal/profile` | Several vaults side by side |
| `internal/sshx` | SSH connections and terminals |
| `internal/touchid` | Fingerprint unlock on a Mac |
| `api.go` | Everything the window can ask for |
| `confirm.go` | Asking who is there before a secret is used |
| `frontend/src` | The interface (React and TypeScript) |

The first profile's vault is `OpsLocker/vault.oplk` in your user config folder. On a
Mac that is `~/Library/Application Support/OpsLocker`. Other profiles have a folder
each in `OpsLocker/profiles`. Settings shows the exact path.

## Contribute

See [CONTRIBUTING.md](CONTRIBUTING.md). Planned next: one-click Kubernetes access
and saved commands.

**Maintainers:** to release, update `VERSION` and `CHANGELOG.md`, then push a tag such
as `v1.0.0`. GitHub Actions tests it, builds every download and leaves a draft
release to check and publish.

## Licence

[Apache 2.0](LICENSE). The libraries and fonts inside the app have their own
licences, listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

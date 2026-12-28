# OpsLocker

[![CI](https://github.com/sultanhaseeb/OpsLocker/actions/workflows/ci.yml/badge.svg)](https://github.com/sultanhaseeb/OpsLocker/actions/workflows/ci.yml)
[![Licence: Apache 2.0](https://img.shields.io/badge/licence-Apache_2.0-blue)](LICENSE)

Keep your servers, SSH keys and logins in one encrypted file on your laptop, and
connect with one click. There is no account, no server and no cloud.
[Why it is secure](#security)

![The OpsLocker window with servers and logins grouped by project, and tags to filter them](docs/screenshot.png)

- **Servers:** save the address, username, PEM key or password. Click
  Connect to open an SSH terminal inside the app.
- **Logins:** save the web address, username and password. Click to open the
  site, or copy the password.
- **Variables:** save a name and a value, such as an API key. Click to copy the value.
  If it expires, add the date, and OpsLocker reminds you some days before.
- **Projects and environments:** group by project, and label items with your own
  environments. You start with Prod. A terminal in a red environment has a red line.
- **Tags:** add as many as you like, such as a region or a tool, and filter by them
  together with the project and environment.
- **Tasks:** write down what to do and when, such as "Start the VM" on Monday at
  09:00. OpsLocker reminds you before the time, and again every few minutes until
  you mark it as done.
- **Backup to S3:** save an encrypted copy in your own bucket and restore it on another
  computer. [How to set it up](docs/s3-backup.md).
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

OpsLocker works like a safe at home. Everything is inside one locked file on your
laptop, your master password is the key, and nobody else has a copy.

### How the vault opens

```mermaid
flowchart TD
    P["🔑 You type your master password"] --> A["Argon2id<br/>slow on purpose,<br/>needs 256 MiB of memory"]
    A --> K["Password key"]
    F["👆 Or, on a Mac, you use your finger"] --> S["Secure Enclave chip<br/>works only after<br/>a match"]
    S --> C["Chip key"]
    R["📝 Or, if you forgot it,<br/>your recovery key"] --> RK["Recovery key pair"]
    K -->|unwraps| D["Data key<br/>random, 256 bits"]
    C -->|unwraps| D
    RK -->|unwraps| D
    D -->|decrypts| V["🔓 Your vault<br/>servers, logins, variables, tasks"]
```

1. **Your password becomes a key.** Argon2id mixes it with random data, the salt. It is
   slow and needs a lot of memory, so guessing passwords is slow and expensive too.
2. **That key unwraps the data key**, a random key that was made for your vault.
3. **The data key decrypts the vault** with XChaCha20-Poly1305. When you lock
   OpsLocker, it drops the keys and the decrypted vault.

**Your master password is not saved anywhere.** So how does OpsLocker know that it is
right? It tries it. The right password makes the key that fits. A wrong one makes a
different key, and the lock does not open. There is no saved password to compare with,
and none to steal.

**Touch ID does not save it either.** The Secure Enclave, a security chip in your Mac,
holds a key that works only after a fingerprint match and never leaves the chip. If
someone adds or removes a fingerprint on the Mac, that key stops working and OpsLocker
needs your password.

**A recovery key is optional.** It is a random code of 32 letters and digits that you
write on paper. It opens the vault if you forget the master password, and then you set a
new one. OpsLocker shows the code once and does not save it: the vault keeps only a
public key made from it, which can lock but not unlock. So the code still works after you
change your password. If you make a new code, the old one opens nothing you save later.

### What is in the file

```mermaid
flowchart TB
    subgraph file["📄 vault.oplk, the file on your disk"]
        H["👁️ Readable<br/>format, Argon2id settings, salt"]
        W["🔒 Encrypted<br/>data key, once for the password<br/>and once for a recovery key"]
        subgraph body["🔒 Encrypted: everything you save"]
            N["Names, addresses,<br/>usernames, tags, tasks"]
            X["🔒 Encrypted again<br/>passwords, private keys,<br/>variable values"]
        end
        H ~~~ N
        W ~~~ X
    end
```

- A person who copies the file can't see your secrets, and can't see which servers
  or accounts you have.
- If someone changes the encrypted data or its settings, the vault does not open.
- Secrets have a second layer, so they stay encrypted in memory while the vault is
  open, until you use one.
- Backups are encrypted in the same way.

### What happens when you use a secret

The vault is careful even when it is open. With **Confirm that it's you** on in
Settings, OpsLocker asks for your fingerprint or master password each time:

```mermaid
sequenceDiagram
    actor You
    participant App as OpsLocker
    participant Vault
    You->>App: Copy the password
    App->>You: Is it you?
    You->>App: Fingerprint or master password
    App->>Vault: Decrypt only this password
    Vault->>App: Password
    App->>You: Copied
    Note over App: Clears the clipboard<br/>after 20 seconds
```

- It asks before it shows or copies a password or variable, and before it connects in
  the environments you choose, such as Prod. So a program that can only click in the
  window can't use those secrets.
- One answer allows one action, for one item.
- A copied password leaves the clipboard after 20 seconds, or when the vault locks. You
  can change the time.
- It turns on by itself when you set up Touch ID. Turning it off needs your
  fingerprint or password too.

### More protection

- **Nothing goes to us.** There is no account, server or tracking. The app itself
  connects only to the servers you save, and its window is blocked from loading
  anything from the internet. If you set up S3 backup, it runs your AWS CLI, which sends
  the encrypted file to your own bucket.
- **It locks itself** when you are idle for 5 minutes, when the laptop sleeps and, on a
  Mac, when the screen locks. You can change the time.
- **Private keys stay inside.** OpsLocker never writes a saved key to disk as plain
  text. SSH runs inside the app.
- **It notices a fake server.** You confirm each server's fingerprint once. If it
  changes, OpsLocker stops before it sends your login.
- **Profiles are separate.** One profile's password does not open another. Unlocking a
  different profile closes the terminals of the one before.
- **You can check all of this.** The code is open, and GitHub builds the downloads from
  it. See [Install](#install) to verify yours.

### What it can and can't stop

| What happens | Are your secrets safe? |
| --- | --- |
| Your laptop is lost or stolen while the vault is locked | ✅ Yes, with a strong master password |
| Someone copies the vault file or a backup | ✅ Yes, with a strong master password |
| Someone uses your laptop while the vault is locked | ✅ Yes |
| Someone adds their fingerprint to your Mac | ✅ Yes, Touch ID stops opening the vault |
| Someone, or an AI agent, clicks in the open window | ⚠️ Only what needs a confirmation |
| Someone knows your master password, or has your recovery key, and has the file | ❌ No |
| Malware is already running on your laptop | ❌ No |

Malware can record your master password as you type, or read the app's memory while the
vault is unlocked. No password manager can fully prevent that. For your most important
servers, use short-lived credentials or a hardware key as well.

The file is only as strong as your master password. OpsLocker needs at least 12
characters. A sentence that only you would think of works well.

### Know this too

- If you forget the master password, only a recovery key can help, and nobody can make
  one for you afterwards. Make one in Settings while you can still open the vault. Each
  profile has its own.
- Keep the recovery key away from your laptop. It also needs the vault file, so save a
  backup of each profile somewhere else, such as a USB stick or [your own S3
  bucket](docs/s3-backup.md). The daily backups are on the same laptop.
- A backup opens with the password and recovery key that it had when you made it. One
  from before you made the recovery key does not open with it.
- OpsLocker 1.1.0 and older can't open a vault that has a recovery key.
- Profile names are not encrypted, because the lock screen shows them.
- After you import a PEM file, the original is still on your disk. Test the
  connection, then delete it.
- Reminders say what a task is, or which variable expires, only while its vault is
  unlocked. While it is locked, they say only that there is a task or a variable. On a
  Mac they also come when the app is closed: when you quit, macOS gets the times of the
  next reminders, and not the names. On Windows, reminders show inside the app.
- In an environment that does not ask, anything that can click in the unlocked window
  can connect to its servers and use the terminal. The same goes for a terminal that
  is already open. Lock OpsLocker before you let an AI agent control your screen.
- Open terminals keep running while the vault is locked. They are hidden and take
  no input.

This code has not had an independent security review. To report a problem, see
[SECURITY.md](SECURITY.md).

## Where things are

| Path | What it is |
| --- | --- |
| `internal/vault` | Encryption and the vault file |
| `internal/profile` | Several vaults side by side |
| `internal/sshx` | SSH connections and terminals |
| `internal/s3` | Copies in an S3 bucket, through the AWS CLI |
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

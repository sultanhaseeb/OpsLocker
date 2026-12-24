# Changelog

This project uses [semantic versioning](https://semver.org).

## 1.1.0

- Variables: a new type of item with only a name and a value, such as an API key
- Tasks with a date and time. Choose when the first reminder comes and how often it
  repeats until the task is done. Reminders show in the app and, on macOS and Linux,
  as notifications. On a Mac they also come while the app is closed
- A fingerprint or the master password each time before a password is shown or copied,
  and before connecting to a server in Prod. This turns on with Touch ID; Settings has
  a choice for each environment

After you use this version, don't open the vault with 1.0.0 again: it would drop your
tasks and these settings.

## 1.0.0

The first release.

- One encrypted vault for servers, SSH keys and website logins
- SSH terminals inside the app, with one click
- A check of each server's identity, with a warning when it changes
- Several profiles, each with its own vault and master password
- Projects, your own environments, and tags, with filters for all three
- Unlock with Touch ID on a Mac, with no button to click
- Auto-lock when you are idle, when the laptop sleeps and, on a Mac, when the
  screen locks
- Clipboard clearing and encrypted backups
- Light and dark appearance
- Builds for macOS, Windows and Linux

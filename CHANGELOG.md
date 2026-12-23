# Changelog

This project uses [semantic versioning](https://semver.org).

## Unreleased

- Tags for servers and logins, and filters for tags and projects above the list
- Add, rename, recolour and delete environments. New profiles start with Prod, and
  existing vaults keep Dev, Staging and Prod
- Several profiles, each with its own vault and master password. An existing vault
  becomes the first profile, in the same place
- Touch ID waits inside the lock screen, with no button to click and no macOS box
- The vault now locks when a Mac's screen locks

## 1.0.0

The first release.

- One encrypted vault for servers, SSH keys and website logins
- SSH terminals inside the app, with one click
- A check of each server's identity, with a warning when it changes
- Projects, and labels for dev, staging and prod
- Unlock with Touch ID on a Mac
- Auto-lock, clipboard clearing and encrypted backups
- Light and dark appearance
- Builds for macOS, Windows and Linux

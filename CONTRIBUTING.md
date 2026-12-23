# Contributing to OpsLocker

Bug reports, fixes and ideas are welcome.

## Before you start

- For a small fix, open a pull request.
- For a new feature, or any change to the encryption or the vault file, open an
  issue first so that we can agree on the approach.
- For a security problem, follow [SECURITY.md](SECURITY.md). Do not open an issue.

## Set up

The [README](README.md#build-it-yourself) lists what you need.

```sh
make run    # build and start the app
make test   # run all the tests
```

To keep your own vault out of the way while you work, use another folder:

```sh
OPSLOCKER_DIR=/tmp/opslocker-dev make run
```

## Rules for the code

- Secrets stay in Go. The page gets a password only when the user asks to see it,
  and it never gets a saved private key.
- Never log a password, a key or the arguments of a call.
- Check the lock and the input in `api.go`. Do not rely on the page for that.
- The page loads nothing from the internet, so bundle fonts, icons and scripts.
- Add a test for each change in `internal/vault` and `internal/sshx`.
- Run `gofmt` on Go code.
- A new library needs a good reason, since each one can reach the secrets. If you
  add one, run `python3 scripts/notices.py`.

By contributing, you agree that your work is under the [Apache 2.0 licence](LICENSE).
Please also follow the [code of conduct](CODE_OF_CONDUCT.md).

# Inbie

Inbie is a local-first mail client for macOS. Each custom-domain alias gets its own Space, and your own agent can read your mail through a local CLI.

Your mail, its index, and the rules that sort it stay on your Mac. A small core runs in the background and serves the app and the `inbie` CLI over a Unix socket that only your account can open.

> [!WARNING]
> **Inbie is in early development.** There is no app yet, only the core and the CLI.

## Example

Run the core with a config in `bin/`:

```sh
task run
```

Ask it how it is, from another terminal:

```sh
task cli -- status
# core:    running
# version: dev
# socket:  bin/inbie.sock
```

## Config

Rules live in `~/.config/inbie/config.toml`. The core reloads the file when it changes, and keeps the last good rules when an edit breaks it:

```toml
[spaces.work]
color = "blue"
symbol = "briefcase"
aliases = ["hello@app1.com", "billing@app1.com"]
```

Check a file without the core:

```sh
inbie config --check
```

## Development

See the [developer guide](contribute/developer-guide.md).

## License

Inbie is distributed under the [GNU Affero General Public License v3.0](LICENSE).

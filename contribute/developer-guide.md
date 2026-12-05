# Developer guide

## Requirements

- Go 1.27
- [Task](https://taskfile.dev)
- For the Mac app: Xcode 26 or later and [XcodeGen](https://github.com/yonaskolb/XcodeGen)

The Go tools (golangci-lint, govulncheck, buf, sqlc) are pinned in `tools/go.mod` and run through `go tool`. No other Go tool is installed globally.

## Development

```sh
task setup    # download the modules and build the Go tools
task build    # build bin/inbie
task run      # run the core on bin/inbie.sock with bin/config.toml and bin/data/
task cli -- status
task test     # tests, with the race detector
task lint     # golangci-lint
task tidy     # fail when go.mod or go.sum is not tidy
task vuln     # govulncheck
task check    # lint, test, tidy and vuln
```

Every tool call runs with `GOWORK=off`, because `go tool -modfile` does not work in workspace mode, and with `CGO_ENABLED=0`: the core has no cgo, so it cross-compiles with plain `go build`.

## Database

The core keeps mail in one SQLite file through `modernc.org/sqlite`, a SQLite build in pure Go. The schema is in `internal/storage/sqlite/migration/`, and `sqlite.Migrate` applies it with goose. Each phase adds its tables in a migration of its own.

The queries are in `internal/storage/sqlite/queries/`, and sqlc generates their Go code into `internal/storage/sqlite/gen/`. Search is the exception: it builds its SQL by hand in `internal/storage/sqlite/search.go`.

```sh
task sqlc-gen   # generate the query code after changing a .sql file
```

`server run` keeps the database at `inbie.db` in `--data-dir`, which defaults to `~/Library/Application Support/Inbie/`; `task run` uses `bin/data/`.

## Keychain

The core keeps each account's password in the keychain, as a generic password of the service `dev.vumht.inbie.account` under the account's ID. It reaches Security.framework through purego, so it needs no cgo. A build without `--keychain-access-group` uses the login keychain; a signed build passes its access group and uses the data protection keychain, which an unsigned build cannot open. The core logs which one it uses at start.

The tests that write to the real keychain run only when asked, and delete what they add:

```sh
INBIE_KEYCHAIN_TEST=1 go test ./internal/keychain/
```

## IMAP library

The core uses go-imap v2 through a fork, [`tuanvumaihuynh/go-imap`](https://github.com/tuanvumaihuynh/go-imap/tree/inbie), which `go.mod` points to with a `replace` line. Its `inbie` branch is upstream v2.0.0-beta.9 plus one commit that adds Gmail's `X-GM-MSGID`, `X-GM-THRID`, and `X-GM-LABELS` fetch items and the `X-GM-RAW` search key. To change the library, commit on that branch, push, then run `go mod edit -replace github.com/emersion/go-imap/v2=github.com/tuanvumaihuynh/go-imap/v2@<commit>` and `go mod tidy`. To move to a newer upstream, rebase the branch onto the new tag.

## Sync

`server run` syncs every account in the background, one loop per account. The first sync fetches headers newest first, in batches of 500 that each commit with the mailbox's resume state, so a killed core carries on where it stopped. After that, IDLE watches the inbox (All Mail on Gmail) and the other mailboxes are checked every 3 minutes. A second loop fetches bodies, newest first, until they take 2 GiB. The tests run the whole sync against an in-memory IMAP server, so they need no network.

## Layout

One binary, `inbie`, is both the core (`inbie server run`) and the CLI. The core keeps its socket, database, and logs in `~/Library/Application Support/Inbie/`, and reads rules from `~/.config/inbie/config.toml`.

Only one core serves a socket. `server run` fails with `server endpoint is already in use` when a core answers on the socket, and otherwise replaces the file left there.

## Mac app

The app is in `macos/`. XcodeGen makes `Inbie.xcodeproj` from `macos/project.yml`; the project is not committed. `macos/InbieKit` is a local Swift package with the generated API code and the client that speaks Connect over the core's Unix socket. A build phase runs `task build` and copies the binary into `Inbie.app/Contents/Helpers/Inbie Core.app`.

```sh
task macos:gen      # generate Inbie.xcodeproj
task macos:build    # build Inbie.app into bin/DerivedData/
task macos:test     # build the core and run the InbieKit tests
task macos:lint     # swift format lint
task macos:format   # format the Swift code
task macos:open     # generate the project and open it in Xcode
```

## Protocol

The API is in `proto/`, a Buf module and its own Go module, `github.com/tuanvumaihuynh/inbie/proto`, which the root module replaces with `./proto`. The generated code is committed: Go under `proto/gen/go/`, Swift under `macos/InbieKit/Sources/InbieKit/Generated/`.

```sh
task proto:gen      # generate the Go and Swift code after changing a .proto file
task proto:format   # format the protos
task proto:check    # lint, format check, generated-code check, build and tidy
```

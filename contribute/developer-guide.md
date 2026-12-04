# Developer guide

## Requirements

- Go 1.27
- [Task](https://taskfile.dev)
- For the Mac app: Xcode 26 or later and [XcodeGen](https://github.com/yonaskolb/XcodeGen)

The Go tools (golangci-lint, govulncheck, buf) are pinned in `tools/go.mod` and run through `go tool`. No other Go tool is installed globally.

## Development

```sh
task setup    # download the modules and build the Go tools
task build    # build bin/inbie
task run      # run the core on bin/inbie.sock with bin/config.toml
task cli -- status
task test     # tests with the race detector
task lint     # golangci-lint
task tidy     # fail when go.mod or go.sum is not tidy
task vuln     # govulncheck
task check    # lint, test, tidy and vuln
```

Every tool call runs with `GOWORK=off`, because `go tool -modfile` does not work in workspace mode.

## Layout

One binary, `inbie`, is both the core (`inbie server run`) and the CLI. The core keeps its socket, database, and logs in `~/Library/Application Support/Inbie/`, and reads rules from `~/.config/inbie/config.toml`.

Only one core serves a socket. `server run` locks `<socket>.lock` for as long as it runs. It exits with status 3 when another core holds the lock. Holding the lock, it replaces a socket file left at the path, and refuses a path that holds any other kind of file.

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

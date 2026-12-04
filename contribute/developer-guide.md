# Developer guide

## Requirements

- Go 1.27
- [Task](https://taskfile.dev)

The Go tools (golangci-lint, govulncheck, buf) are pinned in `tools/go.mod` and run through `go tool`. Nothing else is installed globally.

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

## Protocol

The API is in `proto/`, a Buf module and its own Go module, `github.com/tuanvumaihuynh/inbie/proto`, which the root module replaces with `./proto`. The generated Go and Swift code is committed under `proto/gen/`.

```sh
task proto:gen      # generate the Go and Swift code after changing a .proto file
task proto:format   # format the protos
task proto:check    # lint, format check, generated-code check, build and tidy
```

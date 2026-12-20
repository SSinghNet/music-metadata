# music-metadata

Stateless Go service for looking up artists and releases over gRPC and HTTP.

- `cmd/server`: gRPC server, HTTP gateway and shutdown
- `cmd/musicmetadata`: CLI that searches with `-query`
- `internal/server`: gRPC handlers and error codes
- `internal/metadata`: merges sources, picks editions and scores matches
- `internal/musicbrainz`: required source, used for all search and lookup
- `internal/listenbrainz`, `internal/wikipedia`: optional sources, connected in `internal/metadata/extras.go`
- `internal/httpx`: shared rate limiting and retry

The proto and generated code are in the `music-contracts` repo. To add an optional source, implement `metadata.Extra`, add it to `NewLiveService`, and add a `Source` value to the contract.

## Commands

```sh
go run ./cmd/server
go build ./...
go vet ./...
go test -race ./...
```

Tests are offline. Running the server or the CLI calls live APIs.

To build against an unpublished contract, create a `go.work` that uses `.` and `../music-contracts`. It is gitignored.

## Comments and decisions

- Write no comments in code. This includes doc comments, TODOs and commented-out code. The only exceptions are functional directives such as `//go:build` and generated markers such as `// indirect` in `go.mod`.
- Use names and tests to make code clear. Check Go code with `grep -rnE '(^|[[:space:]])//|/\*' --include='*.go' .`, which should print nothing but directives.
- Record why a decision was made in `docs/adr/NNNN-title.md`, with Status, Context, Decision and Consequences. Write one only for a real decision.
- Never invent a reason. If the reason is not in the code, history or an ADR, ask.
- Read the relevant ADRs before changing behaviour they cover.

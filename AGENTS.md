# music-metadata

Go CLI for looking up music metadata. It uses only the standard library.

- `cmd/musicmetadata`: the CLI. It takes one flag, `-query`, and prints nothing without it
- `internal/musicbrainz`: artist and release group search
- `internal/lastfm`: an empty stub. Last.fm lookup does not work yet

## Commands

```sh
go run ./cmd/musicmetadata -query "Radiohead"
go build -o musicmetadata ./cmd/musicmetadata
go vet ./...
```

There are no tests yet. Running the CLI calls the live MusicBrainz API.

## Comments and decisions

- Write no comments in code. This includes doc comments, TODOs and commented-out code. The only exceptions are functional directives such as `//go:build` and generated markers such as `// indirect` in `go.mod`.
- Use names and tests to make code clear. Check Go code with `grep -rnE '(^|[[:space:]])//|/\*' --include='*.go' .`, which should print nothing but directives.
- Record why a decision was made in `docs/adr/NNNN-title.md`, with Status, Context, Decision and Consequences. Write one only for a real decision.
- Never invent a reason. If the reason is not in the code, history or an ADR, ask.
- Read the relevant ADRs before changing behaviour they cover.

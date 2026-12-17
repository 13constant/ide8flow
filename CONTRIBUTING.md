# Contributing to ide8flow

Use [GitHub Issues](https://github.com/13constant/ide8flow/issues) for reproducible bugs or proposals. For a vulnerability, follow the [private reporting instructions](SECURITY.md).

## Local development

Use Go 1.26 or newer. Run `go run .` from the root. The frontend and project skills are embedded in the binary, so restart after editing them. No JavaScript package install is required.

- The root entry point starts the server. `backend/` handles HTTP, design generation, project revisions and exports.
- `backend/internal/artwork` handles image model discovery, generation and raster processing.
- `backend/internal/workdb` manages SQLite connections, caching and change events.
- `web/assets` contains browser modules and styles. Keep features in focused modules.
- `agentkit` contains the instructions, skills and attribution files copied into projects.

Use an isolated workspace for tests. Keep real API keys, database files, login cookies, invitations and private projects out of commits, test fixtures and issue reports. Use a mock provider for automated tests.

## Before a pull request

```sh
go test -count=1 ./...
go vet ./...
go build .
```

Run `gofmt` on changed Go files. For interface changes, check keyboard navigation and a narrow viewport. For persistence changes, reopen a saved project. For export changes, test the links from the downloaded ZIP.

Describe what changed, what you tested and any limitations. Use an anonymous example for screenshots. Include license notices for new third-party material. Contributions are accepted under the [Apache License 2.0](LICENSE).

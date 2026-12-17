# Self-hosting ide8flow

[Quick start](../README.md) · [Studio guide](studio.md) · [Security](../SECURITY.md)

## Run locally

With Go 1.26 or newer installed, run `go run .` in the repository and open [ide8flow](http://127.0.0.1:8080). Go serves the frontend and API from the same process. The frontend has no build step.

A local guest workspace is tied to your browser session. Sign up inside Studio before switching devices if you want to keep access. Leave the server bound to loopback for personal use. A local workspace can still contact external services when you enable AI, web research, moderation or remote preview assets.

## Docker Compose

From the repository root, run `docker compose up --build -d`. Open [Studio](http://127.0.0.1:8080/studio) after the build finishes. Use `docker compose logs -f` to inspect startup and `docker compose down` to stop the service. The named volume mounts at `/data`. Removing that volume deletes the workspace. The container listens on all interfaces internally and Compose publishes the port only on the host loopback address.

## Configuration

Set environment variables in the process that launches the app. For Docker, add the names you need to the service environment. Keep secret values out of version control. A server-level model key can incur costs for everyone with access to your instance.

| Variable | Value |
| --- | --- |
| `IDE8FLOW_AI_URL` | Provider API base URL, including its version path such as `/v1` |
| `IDE8FLOW_AI_MODEL` | Provider model with text output |
| `IDE8FLOW_AI_KEY` | Provider token, when required |
| `IDE8FLOW_ADDR` | Listen address. Defaults to `127.0.0.1:8080`. |
| `IDE8FLOW_DATA` | Base path for the database, migration source and sidecars. Defaults to `data/workspace.json`. |
| `IDE8FLOW_GENERATION_WORKERS` | Number of simultaneous generation requests. Defaults to 4. Additional requests wait for a slot and can be canceled. |
| `IDE8FLOW_MODERATION_KEY` | Optional server-only OpenAI API key for additional text checks with `omni-moderation-latest`. Keep it separate from OpenRouter credentials. |
| `IDE8FLOW_BLOCK_PROFANITY` | Strong language filtering defaults to on. Set to `0` to allow ordinary profanity while retaining the other safety checks. |
| `IDE8FLOW_SECURE_COOKIES` | Set to `1` when the public origin uses HTTPS. |

Settings with the legacy `SPINDLE_` prefix still work when the corresponding `IDE8FLOW_` variable is unset. Existing cookies and local workspace preferences survive the rename.

## Workspace upgrades and backups

1. Stop the old server. Back up the full private data directory and keep a copy of the original executable. Use local storage outside cloud sync and shared network folders on the VPS.
2. Launch the new executable with the same working directory and `IDE8FLOW_DATA`. The first launch imports an existing JSON snapshot and verifies project contents in a transaction. The old JSON remains unchanged. Subsequent launches use the SQLite file, which has the base path plus `.sqlite`.
3. For a filesystem backup, stop the server first. Preserve the database, any adjacent `-wal` and `-shm` files, `.openrouter.key` and `.projects` together. Protect backups as private credentials. Copying only the main file from a live database can lose committed changes.
4. For rollback with recent edits, stop the server and use the current executable with `--export-workspace /private/backup/fresh.json`. This reads the entire workspace for an offline export and refuses to overwrite existing files. Restore that JSON to the expected base path in a separate directory with matching project and key sidecars before starting the old executable. The original migration JSON only represents data at upgrade time.

## Preview privacy and deployment

The preview sandbox blocks scripts, external form submission and network requests from scripts. Remote HTTPS images, media, fonts and styles are disabled by default. Users can allow them in Studio settings or the shared preview. Exported HTML keeps the original asset references. Review source before publishing it. Deploy over HTTPS with secure cookies enabled. Review the [Terms](../web/terms.html) and [Privacy notice](../web/privacy.html) with the actual operator’s identity, contact details and retention practices before public release.

Run one server process per workspace. Share URLs only with people who can reach your server. The app does not provide verified account recovery or a managed backup service.

## Running a small instance

The Go package `backend/internal/workdb` uses SQLite in WAL mode with durable commits, a single writer, two to four readers and per-project event subscriptions. The server uses a 16 MiB response cache. The browser requests a project summary, opens a single document and saves changed screens with revision checks. A generation checkpoint stores the new page and its affected links. Proxy `/api/projects/{id}/events` and generation responses without buffering. A browser can fall back to revision checks if streaming is unavailable.

For a single-core Linux VM with 2 GiB of RAM, start with `GOMAXPROCS=1`, `GOMEMLIMIT=1200MiB` and `IDE8FLOW_GENERATION_WORKERS=4`. GOMEMLIMIT is a soft Go runtime target. Measure process RSS, queue time, disk latency, remaining disk space and provider throttling with representative workloads before raising concurrency. No browser automation or model runs on the VPS. A Linux amd64 build can be produced with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o ide8flow .`.

For a two-vCPU Linux VM with 4 GiB of RAM, start with `GOMAXPROCS=2` and `GOMEMLIMIT=2600MiB`. Compare four and eight generation slots before raising the default. A local CPU-affinity test is a starting point. Use the VPS disk, a realistic project mix and your provider's response times when choosing production settings.

Run `go test ./...` for the regression suite. Run `IDE8FLOW_SCALE_TEST=1 GOMAXPROCS=1 GOMEMLIMIT=1200MiB go test -count=1 -run '^TestWorkspaceScale$' -v ./backend` for synthetic, temporary workspaces with eight screens per project. This includes preparing HTTP requests and persisting a change. It excludes provider calls, browser rendering and network time.

For a mixed workload with streamed model responses, see [Capacity tests and operating budget](capacity.html) and [the underlying data](capacity.csv). Run `IDE8FLOW_PRESSURE_CPUS=2 IDE8FLOW_PRESSURE='100,8,8,2000,1000,10,46' go test -count=1 -run '^TestGenerationPressure$' -v ./backend` on a non-production host. The seven fields are simultaneous editors, generation slots, submitted jobs, simulated milliseconds per generated screen, time in milliseconds over which jobs arrive, seconds of editing, and KiB of HTML per page. Separate runs with a semicolon in the environment variable. The test uses temporary data and a loopback provider with synthetic credentials. One CPU uses a 1200 MiB Go memory target and two use 2600 MiB. On Windows the test attempts to pin the child server to logical CPU 0 or CPUs 0 and 2. On Linux use a CPU quota or process affinity for a strict CPU budget. The server prints measured CPU in single-core units and peak resident memory. To collect profiles, create `backend/.local` and set `IDE8FLOW_PRESSURE_PROFILE=1`.

To compare the two worker counts with the same incoming traffic, use an isolated two-vCPU Linux machine. This example runs about four to five minutes and requires no OpenRouter key. On the test machine, leave headroom for the load generator and simulated provider in the parent process.

```sh
go test -c -o ./ide8flow-pressure.test ./backend
IDE8FLOW_PRESSURE_CPUS=2 \
IDE8FLOW_PRESSURE='100,4,80,2000,90000,100,46;100,8,80,2000,90000,100,46' \
./ide8flow-pressure.test -test.run='^TestGenerationPressure$' -test.v -test.timeout=10m
```

The benchmark checks completed pages and revisions. Compare `save95` in milliseconds and `first95` in seconds together with the number of queued requests. A passing test can still have unacceptable delays.

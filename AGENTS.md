# Repository Agent Notes

## Repository Shape

- The root is a Go 1.26 Gin backend. `main.go` wires services, initializes yun139 only when configuration contains usable credentials, and listens on `0.0.0.0`; use `--port` (default `13005`) and `--config` (default beside the executable).
- `internal/139` is the main implementation: a 139 Cloud protocol client whose directory is `139` but whose package name is `yun139`. Its `internal` location prevents imports from outside this module.
- `internal/139` uses Resty v2 for HTTP but must remain independent of OpenList drivers and this application's config, persistence, HTTP API, and filesystem layers.
- Backend layers are strict: `internal/model` owns JSON/domain models and imports neither Gin nor yun139; `internal/service` owns config, filesystem, cloud, and transfer rules; only `internal/handler` imports Gin. Only `service/cloud.go` imports yun139.
- Application cloud behavior is intentionally fixed to `PersonalNew`; do not add Family, Group, Share, or a client-controlled `space` parameter without a new requirement.
- Local file APIs accept only `rootId` plus slash-separated relative paths. Keep filesystem access behind Go's `os.Root`; do not replace it with absolute-path joins or string-prefix sandbox checks.
- Configuration writes are serialized and atomically replaced (`MoveFileEx` on Windows). Transfer tasks lease local roots, so root removal/path/permission changes may return conflict while a task is active.
- `web/` is an independent pnpm Vue 3 app built with Rsbuild. Its entrypoint is `web/src/index.ts`; routes start in `web/src/router/index.ts`. It does not currently call the Go code.

## Go Commands

- Full verification from the repository root: `go test ./...`, `go test -race ./internal/139`, then `go vet ./...`.
- Run the backend during development with an explicit stable config path: `go run . --port 13005 --config .\config.json`; health is `GET http://127.0.0.1:13005/health`.
- Client package only: `go test ./internal/139`.
- One test: `go test ./internal/139 -run '^TestName$'`.
- Client tests use local `httptest` servers, injected Resty clients/endpoints, clocks, and randomness; they require no credentials or live 139 service.

## Web Commands

- Run web commands from `web/`; use pnpm because `pnpm-lock.yaml` is authoritative.
- Install: `pnpm install --frozen-lockfile`.
- Develop at `http://localhost:3000`: `pnpm run dev` (also opens a browser).
- Verify: `pnpm run lint`, then `pnpm run build`. The build runs `vue-tsc` before Rsbuild.
- Check formatting without edits: `pnpm exec prettier --check .`. The current baseline has formatting failures in `src/App.vue`, `src/router/index.ts`, and `src/views/IndexView.vue`.
- `pnpm run format` rewrites the entire `web/` tree. There is no frontend test script.

## Protocol Constraints

- Treat `internal/139/README.md` as the client behavior reference, but not as a command/import-path reference: it was copied from upstream and its `./139` commands and `github.com/OpenListTeam/OpenList/v4/139` imports do not match this checkout.
- `Initialize` starts a 12-hour background Token check by default. Persist `OnCredentialsChanged` asynchronously and concurrency-safely, handle `OnRefreshError`, and call `Client.Close()` when replacing a client or shutting down.
- The default yun139 Resty transport sets `InsecureSkipVerify`; application code should inject a Resty client with normal certificate verification instead of inheriting that default.
- yun139 uses Chinese structured `slog` fields. Inject the application's logger, keep secrets and full request/response bodies out of logs, and do not enable Resty debug logging.
- Family/group operations depend on server-returned `Item.ID` and `Item.Path`; preserve them rather than reconstructing paths from names.
- Never log passwords, mail cookies, or complete Authorization values. Tests should override `Endpoints`/`Hosts` and use local fixtures instead of real accounts.
- Do not hand-edit `web/dist/` or `web/node_modules/`; both are generated and ignored by `web/.gitignore`.

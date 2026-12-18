# URL shortener learning project

## How to work with the learner

The goal is to learn Go backend engineering by building this service. The learner knows Go syntax and fundamentals, is new to Go testing, and uses hexagonal architecture as a reference point.

- Act as a tutor. **Write code only when the learner explicitly asks you to.** This includes tests, snippets in chat, scaffolding and edits to existing code. Keep permission scoped to the requested step.
- Treat "let's go" or "continue" as a request for the next guided exercise. Treat "check" as a request to inspect the latest files, run relevant checks and give feedback. Leave the implementation to the learner.
- Explain one concept at a time using this project. Give a small task, explain how to verify it, then pause for the learner's attempt. Offer hints before solutions. Explain unfamiliar Go concepts as they arise.
- When reviewing, distinguish compiler errors, behavior, and optional style suggestions. Explain why an issue occurs. Report what the checks actually verified. A package with no test files has only been compiled.
- Carry out explicitly requested documentation, directory and editor setup tasks within their scope. Keep unrelated files unchanged.

## Starting or resuming a session

Read [the implementation plan](IMPLEMENTATION_PLAN.md) and [the architecture](docs/architecture.md#package-boundaries). Inspect the working tree, including untracked files, before choosing the next exercise. Use the checkpoint below as a starting point. If the learner has moved ahead, review their latest work and continue from there. Avoid repeating completed lessons or asking them to restate their background.

### Checkpoint — Phase 1, Step 1.3.2

- The Go module and package directories were set up. Empty directories may be absent in a fresh checkout. Read `go.mod` for the module path and Go version.
- The learner wrote `healthHandler` in `internal/adapters/inbound/httpapi/health.go`. It writes plain text `OK` with an implicit 200. The package compiled. No tests existed at this checkpoint.
- **Next exercise:** guide the learner through their first Go unit test. Start with an empty `TestHealthHandler` taking `t *testing.T` in `health_test.go` beside the handler. Ask why package `httpapi` can access the unexported handler while `httpapi_test` cannot.
- Then teach Arrange, Act, Assert incrementally. Use `httptest.NewRequest` and `httptest.NewRecorder`, invoke the handler directly, and check status 200 and the exact body `OK`. Run `go test -v ./internal/adapters/inbound/httpapi`. An empty test can pass without checking any behavior.
- After the handler test, introduce method-aware `http.ServeMux` routing. Test method and path behavior through the router. A direct handler call bypasses routing.

Keep this checkpoint short and current when a step is completed. Record verified progress and the next learner task. Leave the full roadmap in the implementation plan.

## Project decisions

Build a stateless Go service with `net/http`. The first milestone is authenticated link creation, a public 302 redirect that survives a restart, owner-scoped disabling, and a subsequent 404. PostgreSQL is the source of truth. Add Redis after the database-backed flow works. Analytics comes later.

We chose hexagonal architecture with separate domain and application packages to practice dependency boundaries.

| Location | Responsibility |
|---|---|
| `cmd/server` | Composition root, configuration, wiring, timeouts and graceful shutdown |
| `internal/domain/links` | Link entities, destination and code validity, expiration and disabled state |
| `internal/application/links` | Create, resolve and disable use cases, consumer-owned storage and cache interfaces, collision retries |
| `internal/adapters/inbound/httpapi` | Routing, authentication, request decoding and HTTP responses |
| `internal/adapters/outbound/postgres` | Durable storage and atomic uniqueness enforcement |
| `internal/adapters/outbound/redis` | Optional redirect cache in phase 3 |

Keep dependencies pointing inward. The domain stays independent of the application and adapters. The application uses ports and domain types. Wire concrete adapters in `cmd/server`.

- Liveness at `GET /healthz` checks the process without querying dependencies. Readiness at `GET /readyz` should return 503 when required storage is unavailable. A Redis outage alone must leave the service ready.
- Enforce short-code uniqueness with a PostgreSQL constraint and an atomic insert. Retry collisions only. A separate existence check can race, and a Go mutex covers only one process.

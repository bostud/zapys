## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

Rules:
- For codebase questions, first run `graphify query "<question>"` when graphify-out/graph.json exists. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).
- **Graphify on every message (opt-in per session).** At the start of each session, ask the user whether to use graphify for every message in this session. If yes, begin each turn — including operational ones like commits or test runs — with a `graphify query` (or `path`/`explain`) on the request's topic before reading or grepping raw files. If no, apply only the rules above.

## Development process

- **Spec-driven (OpenSpec).** Every feature or behavior change starts as an OpenSpec change in `openspec/changes/` (proposal → specs → design → tasks) and is agreed before code is written. Current behavior contracts live in `openspec/specs/`. Artifacts are written in Ukrainian; code, identifiers and commit messages in English.
- **TDD.** Each scenario in a spec becomes a failing test first, then the minimal code to pass it, then a refactor. Never mark a task done with red or skipped tests. See [docs/development.md](docs/development.md).
- **Architecture decisions** live in [docs/adr/](docs/adr/). Respect accepted ADRs; to change one, write a new ADR that supersedes it.
  - [0001](docs/adr/0001-modular-monolith-monorepo.md) modular monolith, monorepo with `apps/api` and `apps/web`
  - [0002](docs/adr/0002-hexagonal-architecture.md) hexagonal modules: `domain` → `app` (ports) → `adapters`, wired only in `internal/bootstrap`
  - [0003](docs/adr/0003-module-isolation.md) modules talk only through a module's facade package and own their Postgres schema / Redis key prefix
  - [0004](docs/adr/0004-env-config.md) all configuration from env, read only in `internal/config` (API) and `src/config.ts` (web)
  - [0005](docs/adr/0005-deploy-secrets-in-gcp-secret-manager.md) deploy secrets in Google Secret Manager via Workload Identity Federation, read by `bostud/deploys@v2`
- **Migrations are expand/contract.** Each migration must keep the previous release working (rollback redeploys old images without down-migrations); drop columns/tables only in a later release. One migration changes one module's schema.

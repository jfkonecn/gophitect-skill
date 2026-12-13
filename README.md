# Data Transport Phenomena (DTP)

DTP is a local software engineering planning tool. Specify data contracts, operations, connections and requirements in JSON, inspect the flow, evaluate explicitly selected mathematical models, and export an implementation prompt. It does not implement the planned software.

The architecture follows the separation in [Data Transport Phenomena](https://blog-konecny.xyz/blog/2025/data-transport-phenomena/) and [Taming Coding Agents Using Chemical Engineering Principles](https://blog-konecny.xyz/blog/2026/taming-coding-agents-using-chemical-engineering-principles/): operation contracts define behavior, transport has its own semantics, and model coefficients depend on operating conditions. Local estimates are never treated as proof of system performance.

## Install the CLI and skill

From a fresh clone, run these commands with Make and Go 1.27 or newer installed.

```sh
make install
export PATH="$HOME/.local/bin:$PATH"
dtp --help
```

Run without sudo. The shared `dtp` executable goes in `~/.local/bin`. Add the PATH export to your shell profile if needed. Start a new session in either agent after installation.

| Agent | Personal skill directory | Invocation |
| --- | --- | --- |
| Codex | `~/.agents/skills/data-transport-phenomena/` | `$data-transport-phenomena` |
| [Claude Code](https://code.claude.com/docs/en/skills) | `~/.claude/skills/data-transport-phenomena/` | `/data-transport-phenomena` |

Each directory includes the same skill, schema, documentation and example. Run `make install` again after pulling changes to update both copies. For one agent only, use `make install-claude` or `make install-codex`. Each includes the CLI. If `dtp` is already on PATH, use `make install-skill` for both skills or `make install-claude-skill` or `make install-codex-skill` for one. Use `make install-cli` for just the binary.

Override locations with `BINDIR`, `SKILLS_DIR` (Codex) and `CLAUDE_SKILLS_DIR`. For example, `make install-claude CLAUDE_SKILLS_DIR="$HOME/.claude-work/skills"` targets a custom Claude Code configuration directory. The installed files work independently of the clone.

## Run

Requires Go 1.27 or newer. Linux amd64 is the verified platform for bounded Lua execution. No Node.js, database, or CGO is needed. CSS and TypeScript are built with esbuild’s Go API. Type checks use a development-only Node.js tool.

```sh
go generate ./web
go build -buildvcs=false -o dtp ./cmd/dtp
go test ./...
./dtp spec init MyPipeline -o my-pipeline.json
./dtp spec validate my-pipeline.json --draft
./dtp spec validate examples/create-user.json
./dtp spec analyze examples/create-user.json
./dtp spec render examples/create-user.json -o /tmp/create-user.mmd
./dtp spec render examples/create-user.json -o /tmp/create-user.html
./dtp spec prompt examples/create-user.json -o /tmp/implement-create-user.md
./dtp serve examples/create-user.json --port 8080
```

`-buildvcs=false` supports exported workspaces without intact Git metadata; omit it in a normal clone if VCS stamping is desired.

Open the exact URL printed by `serve` (normally `http://127.0.0.1:8080`). The **Show estimates** checkbox toggles elapsed time and working memory on operations and connections. Units adapt to the magnitude, and a dash means unknown. These are per-invocation estimates. Click a node or connection to inspect it. Editing a bundled equation previews the result directly on the diagram until you apply the change or select another item. Scroll down over the diagram to zoom out and up to zoom in. **Fit** shows the entire flow. Click the zoom percentage to return to 100%. Drag nodes to reposition them, or drag the background to pan. **Reset layout** restores the automatic arrangement. Positions survive recalculation within the page and reset on reload or changes to the graph structure. The full specification editor edits operations, connections, requirements, and model parameters. **Apply** previews locally; **Validate & save** persists; **Recalculate models** evaluates the current editor contents without saving. The server validates in draft mode before saving. Reload discards unsaved edits. A stale file revision produces HTTP 409 so another editor's work is not silently overwritten.

`dtp spec render` writes standalone HTML by default. Select an operation or connection and choose independent **Clock time** and **Working memory** models. On **decode**, try second-order time and exponential memory. With the default 256-byte reference size, the two previews read 0.04176 ms and 7936 bytes. Change the clock speed to update only time. Each section has its own input size (`n`) and coefficients. Choose **No model** to remove one estimate. **Reset inputs** restores the last applied values. **Apply to preview** updates the local specification and marks changed values as estimates.

For custom Lua models, run `dtp serve` with `--models` and select **Apply & recalculate**. The server evaluates the model without saving. **Validate & save** writes to the supplied file, so copy the example first if you want to retain its original contents. Standalone HTML embeds the diagram, model metadata and initial analysis without a CDN. All bundled growth curves have local browser previews.

Use a `.mmd` output path for a static Mermaid flowchart with calculation labels.

Flags follow positional arguments. Run `dtp --help` for the complete command list. `spec init` refuses an existing destination. Other `-o` outputs replace their destination. Validation produces structured errors and warnings; errors return a nonzero exit status. Unknown model inputs are reported explicitly in analysis; `model predict` also returns nonzero for missing inputs or execution errors.

### Multiple plans and migrations

Keep each plan in its own JSON file. Try the bundled example with `dtp serve examples/plans`. The tabs open the current design, migration and target design. To start your own set, run the following from the repository root.

```sh
mkdir -p plans
./dtp spec init Current -o plans/current.json
./dtp spec init Target -o plans/target.json
./dtp spec init Migrate --migration --from current.json --to target.json -o plans/migration.json
./dtp serve plans
```

Use a dedicated directory. The server reads regular JSON files at the top level in filename order and validates each in draft mode. Restart after adding, removing or renaming files. A plan URL such as `/?plan=migration.json` opens that file. Save changes before switching tabs. Each file has its own save token and revision. Single-file serving and exports still work.

Migration plans use `kind: "migration"`. The optional `from_plan` and `to_plan` labels describe the starting and target plans. DTP does not load those files or infer a diff. The starter connects prepare, migrate and verify operations. Use the JSON editor to add or rewire steps. Connections define execution order. Select a node to edit preconditions, implementation details, verification and rollback. Missing checks produce warnings. Export the handoff with `dtp spec prompt plans/migration.json -o migration.md`. DTP only plans the migration.

### Compare paths

Select **Compare paths** in the diagram to see all simple routes from pipeline inputs to outputs. Choose an outcome sequence to highlight it, or expand the step counts to inspect the exact operations and connections. The CreateUser example has six paths. Edits update the estimates on affected routes as you type.

Elapsed time adds all steps sequentially, including transfers. The largest single working set is a per-step estimate. Concurrent execution, buffer lifetimes, shared data and join semantics require separate analysis for actual peak memory and latency. Missing values are shown independently for each metric. Routes describe graph connectivity, without testing whether all branch conditions can occur together. Loops are reported and repeated visits are excluded. Use **Load more paths** for large graphs.

## Frontend development

The SVG renderer uses the [Dagre browser bundle](https://github.com/dagrejs/dagre/blob/master/dist/dagre.esm.js) (3.1.5 including Graphlib) in `web/vendor/dagre.js`. Its MIT notice is embedded in exported pages. The adjacent declaration file describes the subset used by the renderer.

Edit `web/app.ts` and `web/style.css`, then run `go generate ./web` to bundle and minify both into `web/dist/`. The Go renderer embeds those generated files, so rebuild and restart DTP after frontend changes. Keep the generated bundles in version control so a plain `go build` works from a fresh checkout; Go does not run generators automatically.

`make build` generates assets and builds `./dtp`; `make test` regenerates assets before running `go test ./...`. Without Make, run the equivalent Go commands shown above. The generator targets ES2020 browsers, wraps JavaScript in an IIFE, and escapes HTML closing tags for safe inline embedding. Bundling and the production executable require only Go. esbuild removes TypeScript types but does not check them.

### Type checks

Install the pinned development dependency once (and whenever `package-lock.json` changes):

```sh
npm ci
npm run typecheck
```

`npm run typecheck` runs TypeScript's `tsc --noEmit --project tsconfig.json`. It reports errors and exits nonzero without generating JavaScript; esbuild remains the only asset emitter. The configuration enables strict checking, unchecked-index checks, unused-variable checks, and DOM types. `web/types.ts` describes browser-facing contracts; Go remains authoritative for validating JSON at runtime. TypeScript types do not validate JSON received from the editor or server.

```sh
npm run typecheck:watch  # continuous feedback while editing
make typecheck          # equivalent one-shot check
make check              # type checks, asset generation and Go tests
make build              # Go-only asset generation and executable build
```

`make build` and `go generate ./web` do not type-check; run `make check` before handing off changes. Node.js/npm and the pinned `typescript` package are development tools only and are not shipped in DTP. Keep `package-lock.json` in version control and use `npm ci` in CI. See the [TypeScript noEmit documentation](https://www.typescriptlang.org/tsconfig/noEmit) for the separate-checker workflow.

## Specification contract

[`schema/pipeline.schema.json`](schema/pipeline.schema.json) is the version 0.1 JSON Schema, embedded and used for structural validation. The small schema walker supports precisely the keywords used by that file; semantic validation checks identifiers, ports, types, routes, models and quantities. This is not a general-purpose JSON Schema engine.

- Pipeline, operation and connection identifiers are globally unique. Port identifiers are unique within their operation and direction. Identifiers begin with a letter and contain letters, digits, dots, underscores or hyphens. Keep identifiers stable across edits. `$pipeline` is reserved: its source ports are external inputs and its destination ports are external outputs.
- Connections name `from.operation`, `from.port`, `to.operation`, and `to.port`. Types must match by name; an `any` destination explicitly accepts any source. Built-in types are `string`, `number`, `integer`, `boolean`, `bytes`, `object`, and `any`. Define other types under `types`; their descriptions and fields are contracts for human/agent review, not runtime payload validation.
- Operation types are open strings. Initial vocabulary: Transform, Validate, Branch, Read, Write, Mutate, Invoke, I/O, Repeat, Return, Kill, Spawn, Wait, Signal. Adding a type needs no application change. `algorithm` is an optional implementation selection; constraints, errors, and side effects describe behavior independently.
- Ports are required unless `required: false`. A missing required connection is an error in strict mode and a warning under `--draft`. Multiple producers mean possible sources, not an implicit join; declare selection/join guarantees in constraints. Cycles and concurrency are represented but not scheduled or proven.
- Optional `condition.outcome` must equal the source output port. Routes are declarative outcome selection, not code or an expression language. Mutual exclusivity and exhaustiveness are behavioral contracts, not inferred proofs.
- Delivery, ordering and ownership are extensible strings. Missing declarations produce warnings. A buffer has a nonnegative integer or null `capacity` and an explicit `unit`. A null capacity is unknown. The initial tool records these semantics; it does not prove transport behavior.
- Quantities include `value`, `unit` and `status`. Use `known`, `estimated`, or `unknown`. Unknown requires a null value; known/estimated requires a nonnegative finite numeric value. Absence means an optional property is unspecified, not zero. Model parameters use exact unit strings from metadata; automatic conversion and dimensional algebra are not implemented.
- Functional requirements, invariants, assumptions and questions are distinct fields. Questions remain warnings even in strict mode, so reviewable plans can retain explicit open decisions.
- Extra JSON fields at every level are retained, including future metadata. Numeric lexemes are preserved using `json.Number`. Formatting and key order are normalized on save. Duplicate keys, trailing documents, excessive nesting, and documents over 2 MiB are rejected. Specifications select models by ID/version; specification strings are never executed.

### Implementation references

Use `implementation_details` on an operation or connection for free text. Start with a brief summary, then describe the field mappings, business rules, or parameterized SQL and its bindings. The diagram shows the first line on the node. Select it to edit the full text, then use **Validate & save** in live mode. The generated prompt includes the text as design guidance. DTP never executes these snippets.

Map each operation to its code locations in `implementation`. Connections can also list transport code. Each node shows its files, classes or receivers, and functions with their statuses. Hover over a node or connection for full names and notes. Select **Properties · JSON** to edit the mapping. Plans without this field remain valid.

```json
{
  "implementation_details": "Insert the normalized user.\nMap UserRecord.email to users.email. Return a conflict if the unique constraint rejects the insert.",
  "implementation": [
    {
      "file": {"name": "internal/users/store.go", "status": "existing"},
      "class": {"name": "Store", "status": "existing"},
      "function": {"name": "InsertUser", "status": "new"},
      "note": "The existing store supports reads only. Add an atomic insert."
    }
  ]
}
```

Each location requires a file. Use repository-relative paths for project files. Omit `class` for free functions and use it for receiver types in Go. Omit `function` for a file or class reference. Each status applies to its own definition. Use `existing` for a verified definition, `new` for a proposed addition and `unknown` when the source needs checking. Validation checks the reference structure. The planning skill and generated prompt direct the agent to verify symbols in the target repository and reuse compatible functions by default.

### Optional test plans

Select an operation or connection, expand **Test plan**, and choose **Add case**. Enter shared fixtures, dependencies, isolation and cleanup once. Each case has its own file and function references, optional setup, action and expected result. Reuse existing functions and fixtures when compatible. Choose **Apply test plan** before switching nodes, then **Validate & save** in live mode.

```json
{
  "tests": {
    "setup": "Use a clean fixture for each case.",
    "cases": [
      {
        "name": "Duplicate email",
        "file": {"name": "internal/users/store_test.go", "status": "existing"},
        "function": {"name": "TestDuplicateEmail", "status": "new"},
        "setup": "Insert one user.",
        "action": "Insert a second ID with the same normalized email.",
        "expected": "Return duplicate and retain exactly one row."
      }
    ]
  }
}
```

Omit `tests` when no test plan is needed. Node counts describe planned cases. DTP exports a section per case in the implementation prompt and does not run the proposed tests.

## Mathematical models

Each operation and connection accepts two optional references. The example uses `model` for time (`time-linear@1.0`) and `memory_model` for memory (`memory-linear@1.0`). Analysis returns the corresponding `prediction` and `memory` independently. Older `clock-memory@1.0` references still run and split into two linear models when you apply edits in the inspector.

Choose a curve separately for each calculation. For the nonlinear curves, `x = n / scale`, where `scale` is the reference block size in bytes. All four match at one block. The inspector defaults to 256 bytes when switching from linear.

| Growth | Model suffix | Effective work W |
| --- | --- | --- |
| First order | linear | n |
| Second order | quadratic | scale × x² |
| Logarithmic | logarithmic | scale × log₂(1 + x) |
| Exponential | exponential | scale × (2ˣ − 1) |

- Elapsed time in milliseconds is `(fixed_cycles + W × cycles_per_byte) / (clock × 1,000,000) + wait`. Clock speed in GHz affects CPU work only.
- Working memory in bytes is `ceil(fixed_bytes + W × memory_factor)`. Shared buffers, concurrent requests and alternative branches prevent simple addition into a pipeline peak.

Replace the example coefficients with measurements before using them for capacity planning. The simpler `first-order@1.0` model remains available for time-only estimates using `t = k × n`.

This command demonstrates arithmetic with a **synthetic coefficient**, not a performance forecast:

```sh
./dtp model list
./dtp model describe first-order
./dtp model predict first-order --params '{"n":{"value":1024,"unit":"byte","status":"known"},"k":{"value":0.001,"unit":"ms/byte","status":"estimated"}}'
```

For calibrated work, replace `k` with an actual measurement and record hardware, implementation, workload, allocation strategy and measurement provenance in parameter metadata. `--params-file file.json` accepts the same parameter object. `--models directory` discovers additional pairs of metadata JSON and Lua files without recompiling; the server accepts this option too. Duplicate ID/version pairs are rejected. Bare IDs must identify exactly one version; `id@version` selects explicitly.

Copy the bundled metadata format for new models. Declare identifier/version, description, predicted quantity, output unit, required parameters and units, applicability conditions, coefficient descriptions, source, validation status, and uncertainty. `minimum` is a hard input constraint; `validated_maximum` is a declared applicability bound that produces an extrapolation warning. The bundled maximum is illustrative, not experimental evidence. All declared parameters are required; unknown or missing values prevent execution. Additional parameters and unit mismatches are errors. `references` reserves model dependencies for future composition; it is not executed.

A Lua source file defines `function predict(input)` and returns a finite primary value in the declared output unit. An optional second return value supplies working memory as a nonnegative whole number of bytes, exposed as `memory_bytes`. The browser never executes Lua. `/api/analyze` evaluates selected models in a candidate specification; `/api/predict` accepts a registered model ID and parameters. Results include parameters, units, applicability, validation status, missing information and warnings. Applicability stays **unconfirmed** because operating conditions are not machine-verified.

## Execution and local-server boundaries

The runtime third-party dependency is [`github.com/yuin/gopher-lua` v1.1.2](https://github.com/yuin/gopher-lua), installed in the starting module and selected explicitly for this project. It provides a pure-Go Lua interpreter; the standard library provides HTTP, templates, embedding, JSON, atomic file replacement, process supervision and CLI parsing. There are no transitive production dependencies. [`github.com/evanw/esbuild` v0.28.2](https://github.com/evanw/esbuild) is a build-time dependency for bundling/minifying browser assets; its `golang.org/x/sys` dependency supports platform integration. Neither is imported by the DTP executable. The npm `typescript` development dependency provides strict type checks only; its exact version is pinned in `package.json` and `package-lock.json`.

A fresh process of the same executable runs each Lua calculation. Process isolation is necessary because interpreter cancellation alone cannot safely contain parser faults, Go runtime failures or excessive allocation. The worker opens only `math`, with random functions removed; no base, package, OS, IO, debug, network, process, dynamic-loader, or application capabilities are exposed.

On Linux each worker has:

- 64 KiB source and 128 KiB worker-request limits;
- a 250 ms interpreter context deadline and a 2 s parent deadline, including compilation;
- a 1 s CPU limit, 2 GiB hard virtual-address-space limit, disabled core dumps and a small file-descriptor limit;
- a 64 MiB Go GC memory target (a **soft** target, not a hard RSS limit);
- bounded Lua stacks/registry and at most two concurrent workers per DTP process.

A killed worker returns an error; it cannot terminate the planning server. The hard address-space limit includes Go's reserved virtual mappings, so it is intentionally larger than the GC target. This is resource containment with a capability-restricted interpreter, **not** an OS filesystem/network namespace sandbox against hypothetical interpreter vulnerabilities. Non-Linux builds fail closed for Lua execution until equivalent hard limits are implemented. Parsing, editing, rendering and prompt generation remain available there; predictions report the limitation.

`serve` binds only to `127.0.0.1`. It checks the exact Host, a random request token, Origin when supplied, and cross-site fetch metadata; it sends no CORS permissions. POST bodies must be JSON and are size-limited. Requests have deadlines. Saving uses a same-directory temporary file, file sync, rename, and directory sync, retaining an existing file's permissions; symlink destinations are refused. A mutex serializes this server's saves and a revision hash detects prior external changes. Simultaneous non-DTP writers are not coordinated by an OS file lock; use one writer when persisting a specification. The service is intended for a trusted local user, not public or multi-user hosting.

## Tests and project layout

```sh
go test ./...
go test -race ./...
CGO_ENABLED=0 go build -buildvcs=false -o dtp ./cmd/dtp
```

Tests cover JSON round-tripping and precision, extension preservation, schema and semantic validation, invalid ports/operations/routes, atomic saving, model discovery/input checks, finite outputs, invalid/nonterminating/allocation-heavy Lua, prompt generation, HTML escaping, HTTP CSRF/Host protection, stale revisions, and a complete example → validation → prediction → HTML → prompt workflow. Model-execution tests require Linux resource limits.

`cmd/dtp` owns CLI wiring; `internal/spec` owns the document and validation; `internal/model` owns discovery and bounded execution; `internal/analysis` joins contracts to models; `internal/server`, `internal/render`, and `internal/prompt` provide the delivery surfaces. `web` embeds the template, CSS and native Web Components. Business logic remains in Go.

## Agent integration and next steps

[`skills/data-transport-phenomena/SKILL.md`](skills/data-transport-phenomena/SKILL.md) is installed by `make install`. It produces planning artifacts and an implementation prompt.

Current limitations are intentional: JSON-based property editing; simple deterministic graph layout; nominal type compatibility; descriptive transport semantics; no formal branch/concurrency verification; no pipeline critical-path, queueing or throughput calculation; no measured coefficient library; no recursive model composition; Linux-only bounded Lua execution. The CreateUser example also leaves storage selection, hardware calibration, overload policy and idempotency open.

Recommended next work: collect reproducible calibration datasets and uncertainty bounds; add explicit model applicability evidence; introduce typed transport and scheduling contracts with critical-path/queueing models; then improve the editor with schema-driven forms and port-aware graph layout. Keep claims of requirement satisfaction tied to tests and measurements.

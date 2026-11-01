---
name: design-data-flow
description: Plan or revise software data flows using DTP specifications, validate contracts, evaluate performance models, and export a review diagram and implementation prompt. Use for engineering planning; implementation is a separate stage.
---

# Design data flow (draft)

Use the repository's `dtp` CLI and [schema](../../schema/pipeline.schema.json). Read the [application documentation](../../README.md) when choosing quantity statuses, transport semantics, model parameters, or CLI options. This skill is a proposed repository artifact, not an installed skill.

1. Establish external inputs/outputs, functional guarantees, workload and performance targets. Record assumptions and open decisions explicitly. Distinguish a requirement from an estimate.
2. Identify operations by required behavior. Define stable identifiers, typed input/output ports, constraints, error outcomes and side effects. Select an algorithm only when the requirements justify constraining the implementation.
3. Connect explicit ports, including `$pipeline` boundary ports. Define routing outcomes, delivery, ordering, ownership and buffering where known. State concurrency, uniqueness and state-transition invariants. Preserve existing identifiers and extension metadata when revising a specification.
4. Create or update versioned JSON. Represent unknown quantities with `value: null`, an explicit unit and `status: unknown`; omit optional properties only when unspecified. Keep executable mathematics in separately registered models.
5. Run `dtp spec validate <file> --draft` during development. Correct every structural error. Before handoff run strict validation, resolve required-input/type errors, and retain unresolved questions as explicit warnings.
6. Inspect available models with `dtp model list` and `dtp model describe <id>`. Select models whose operating conditions match the design, then run `dtp spec analyze <file>`. Use measured coefficients only with provenance; leave missing coefficients unknown. Label synthetic calculation examples as demonstrations. Report missing information and extrapolation warnings. Operation estimates do not establish pipeline-level latency or throughput.
7. Render `dtp spec render <file> -o <review.html>` for human inspection. Ensure success paths, error outcomes, state changes and concurrency boundaries are represented in the specification; use `dtp serve <file>` for interactive review when needed.
8. Generate `dtp spec prompt <file> -o <implementation.md>`. Check that the prompt contains the full contracts, requirements, data types, connections, effects, invariants, verification obligations, assumptions and questions. Hand off the JSON, visualization, analysis and prompt with remaining uncertainties.

Completion means the planning artifacts are reviewable and validation errors are resolved. Stop at planning unless the user separately requests implementation; producing the prompt does not authorize implementing the design.

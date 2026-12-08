# Simplified MOA backend

This copy keeps the existing project structure and public API, while rewriting the core MOA implementation for readability.

## Rewritten files

- `moa/solution.go` — decision-variable cell, complete solution, indexing and copying.
- `moa/repair.go` — constraint-repair procedure.
- `moa/random.go` — creation of random feasible solutions and initial populations.
- `moa/evaluate.go` — objective function, constraint violations and evaluation details.
- `moa/mother.go` — configuration, run setup, candidate conversion and the three MOA phases.

## Kept unchanged

- `moa/problem.go` — problem definition and Excel input parser. This is kept unchanged to avoid changing how the supplied data is interpreted.
- `moa/export.go` — Excel/CSV output.
- `main.go`, `gui/`, the input workbook, module files and existing tests.

## Behavior-preservation notes

The mathematical formulas, constraint definitions, acceptance rule (`new F <= current F`), phase order, random-number draw order, default settings and exported public function/type names have been retained. The main changes are clearer names, smaller explanatory sections and comments that describe the purpose of each step.

## Validation

The rewritten core files were formatted with `gofmt`, type-checked with a temporary Go 1.23 test harness using a minimal `Problem` definition, and exercised by a deterministic synthetic MOA run. The complete project test suite could not be run in the build environment because the project requests Go 1.27.3 and that toolchain could not be downloaded; the Excelize dependencies were also not available locally. Run `go test ./...` with the project's Go 1.27.3 toolchain and dependencies to perform the full project test suite.

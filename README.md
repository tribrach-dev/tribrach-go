# tribrach-go

The Go instrument for [Tribrach](https://github.com/tribrach-dev/tribrach).
Pre-alpha; nothing is released yet.

It reads the manifest and vectors a project exports from Lean
(`Tribrach.Export` in core) and checks Go code against them.

## Annotate

```go
// Step applies one operation, never going above max.
//
//tribrach:link Counter.counterStep
//tribrach:stamp 0123456789abcdef
func Step(max uint, op Op, n uint) uint { … }
```

- `//tribrach:link <LeanName>` links the function to a Lean definition. A
  linked function must be pure.
- `//tribrach:pure` marks a helper that linked code may call.
- `//tribrach:step lock|read|write|unlock` marks a function as one step of
  a kernel's shell (see Print kernels).
- `//tribrach:guard <LeanName>` marks a function that returns data the rule
  governs; `//tribrach:exempt <LeanName>` marks a caller that skips it on
  purpose (see One rule, every path).
- `//tribrach:stamp` records the Lean stamp the function was last checked
  against. `tribrach-go stamp` writes it; don't edit it by hand.

Symbols are written `importpath.Func` or `importpath.Type.Method`.

## Check: `go vet`

```sh
go install github.com/tribrach-dev/tribrach-go/cmd/tribrach-vet@latest
go vet -vettool=$(which tribrach-vet) ./...
```

The analyzer reads the nearest `tribrach.manifest.json` above each package
(or `-manifest path`). `-allow TRG0306,time.Now` allows codes or functions
in pure code. Every diagnostic names the Lean definition, the reason and the
fix.

| Code | Meaning |
| --- | --- |
| TRG0101 | A directive can't be read |
| TRG0102 | A directive isn't in a function's doc comment |
| TRG0103 | A function links two Lean definitions |
| TRG0104 | A stamp without a link |
| TRG0200 | No manifest, or it can't be read |
| TRG0201 | Drift: the Lean definition changed since the recorded stamp |
| TRG0202 | A link with no recorded stamp |
| TRG0203 | The manifest has no Go link for this Lean name |
| TRG0204 | The manifest links this Lean name to another symbol |
| TRG0205 | The manifest links a symbol in this package that isn't annotated |
| TRG0301 | Clock reads in pure code |
| TRG0302 | Randomness in pure code |
| TRG0303 | I/O in pure code (os, net, log, fmt printing) |
| TRG0304 | Package-level variables in pure code (other than constant ones, below) |
| TRG0305 | Goroutines, channels, select, sync |
| TRG0306 | Iterating over a map (unordered) |
| TRG0307 | Calling a same-package function that isn't marked pure |

TRG0301-TRG0305 are also reported where a pure function is passed an
interface value or function that has the effect, and for helpers in other
packages whose facts show it.

### What the analyzer catches, and what it misses

[`analyzer/GRID.md`](analyzer/GRID.md) is a stress grid: for each rule, one
pure function per way of reaching the effect (directly, through a closure, a
function value, an interface, another package, …), each next to a clean twin.
The cases live in `analyzer/testdata/src/example.com/grid`; their markers are
the answer key, and `go test ./analyzer` fails if the analyzer and the markers
disagree. Known gaps are listed there rather than hidden.

Calls are followed into other packages through facts: an unmarked function
outside the standard library that reaches the clock, randomness, I/O, shared
state or concurrency is reported when pure code calls it or takes it as a
value (the standard library is judged by the list above). Inside a pure
function, calls through an interface or a function parameter are trusted;
instead, every call site of that pure function is checked, and a value whose
concrete type or function is known there must be pure too (an interface
value or parameter of unknown type stays trusted). GRID.md has a row per
rule (clock, randomness, I/O, shared state, concurrency, map order); the
known gaps include a struct field holding a function, writes through pointer
and slice parameters, `maphash`'s random seed, `runtime` facts and ranging
over `maps.Keys`, and the known false alarms are seeded `math/rand`
generators, `fmt.Fprintf` into a local buffer, `net/url`, a shared pointer
that is never changed (`var one = big.NewInt(1)`) and order-free or sorted map
loops.

A package variable that its package never writes acts as a constant and may
be read by pure code: lookup tables, sentinel values, `binary.BigEndian`.
"Never writes" means no assignment, `++`, `&x` or pointer-receiver method
call anywhere in the package, and, for maps, slices and pointers, no use
other than indexing, ranging and `len`, so the memory never escapes.
Exported maps, slices and pointers never count, since any importer could
change their contents. Writes in `_test.go` files don't count, since tests
often swap a clock or reader in. A write to an exported variable from
another package isn't seen. A constant holding a function or a reader is judged by what it
holds: `var timeNow = time.Now` is the clock (TRG0301) and
`var rander = rand.Reader` is randomness (TRG0302), in its own package and,
through facts, in others. If the package also writes such a variable (a
`SetRand` hook), both are reported: the effect it starts with and TRG0304.

The guard row (TRG1201) shows the limits of "one rule, every path": it is
reachability through static calls, so a function passes if it reaches the
rule at all. It misses an early return that skips the rule on one path, a
rule whose answer is ignored, a method value of the source, and the source
read or passed through an interface.

[`analyzer/MUTATION.md`](analyzer/MUTATION.md) is the same question asked
mechanically: each effect (clock, randomness, I/O, shared state) is injected
through each column into an otherwise clean pure function, and the table
records which injections the analyzer reports (all 50 today). It only measures
misses; false alarms are what the grid's clean twins are for.

## Stamp deliberately

```sh
tribrach-go stamp -n     # list stale stamps; exit 1 if any
tribrach-go stamp        # record the manifest's stamps
```

Stamps sit next to each function, never in a shared file, so stamping one
package can't disturb another.

## Generate DTOs: `tribrach-go gen`

```sh
tribrach-go gen -pkg contracts -o contracts.gen.go \
  StartRequest=schemas/meters.start.v1.request.json ...
```

Writes Go types, `DecodeX` and `EncodeX` for each JSON Schema core exported
with `Tribrach.Schema`. Decoders read JSON as core's Lean decoders do
(package `wire`): closed objects, money as decimal strings into `int64`,
RFC 3339 instants into `time.Time`, tagged unions as sealed interfaces.
Encoders refuse to write what their own schema would reject. `-n` checks
the file is up to date. Anything outside the subset core emits is an error,
never a guess.

| Code | Meaning |
| --- | --- |
| TRG0401 | A generated file is out of date with its schemas |
| TRG0402 | A schema uses something the generator doesn't support |
| TRG0403 | A pattern isn't one of core's (`Tribrach.Schema.Pat`) |

`examples/parking-services` checks the generated decoders against verdicts
from Lean and replays exchanges recorded from the Lean model.

## Print kernels: `tribrach-go kernel`

```sh
tribrach-go kernel -pkg billing -o decide.gen.go billing.charge.decide.json
```

A kernel (`tribrach.kernel.v1`) is a pure decision core proved equal to a
Lean definition. `tribrach-go kernel` prints it as Go: a type per
declaration (records as structs, enums as string constants, unions as
sealed interfaces), the decision as one function, and `<Func>Val`, which
`kernel.Run` uses to replay the kernel's cases against the printed code.
`-n` checks the file is up to date. The `kernel` package also has core's
reference `Eval` and `TypeErrors`, and passes core's `kernels.json`.

When the kernel exports a shell order, the printed file says it
(`<Func>Shell`), and `tribrach-vet` checks every function that calls the
kernel: the host functions marked `//tribrach:step lock|read|write|unlock`
(or calling what the lock step returned, as unlock) come in that order
around the call. The check is on the order of first calls in the source.

| Code | Meaning |
| --- | --- |
| TRG1001 | A kernel can't be read or printed (core's type errors) |
| TRG1002 | A printed file is out of date with its kernel |
| TRG1003 | Printed code gives another answer than a kernel case |
| TRG1101 | A shell calls a step before the one the kernel's order puts first |
| TRG1102 | A shell calls the kernel without one of its steps |

`examples/parking-billing` prints core's `billing.charge` decision and
checks its bank's shell.

## One rule, every path

A rule is often applied by one shared predicate, and a common bug is a
second path that reads the data without it: another endpoint, a search
route, an event stream. Mark the function that returns the governed data
`//tribrach:guard <LeanName>`. `tribrach-vet` then checks every function
that calls it: the caller must reach the function linked to that Lean
definition through static calls (directly, or through a helper that reads
state and calls it). A guarded wrapper passes the check on to its own
callers. A caller that skips the rule on purpose is marked
`//tribrach:exempt <LeanName>`, and `tribrach-go exemptions` lists every
such function for review (`-fail` exits 1 if there are any).

An exemption that excuses nothing (TRG1203) is a warning in every Tribrach
instrument. `go vet` has no warnings, so `tribrach-vet` reports it only with
`-unused-exemptions`; run that separately and don't fail the build on it.

```go
//tribrach:guard Access.visible
func (r *Registry) Servers() []string { ... }

func RestStatus(r *registry.Registry, c caller) int {
	return len(r.Servers()) // TRG1201: reads Registry.Servers without applying Access.visible
}
```

Only static calls count; calls through interfaces or function values
aren't followed, and order and data flow aren't checked, so this finds a
forgotten path, not a misused predicate. The cases are core's
`tests/conformance/guards.json`; package `guard` passes them.

| Code | Meaning |
| --- | --- |
| TRG1201 | A caller reads a guarded source without reaching the rule's linked function |
| TRG1202 | A guard names a Lean definition the manifest links to no Go function |
| TRG1203 | A function is exempt from a rule but calls no source it guards (warning; only with `-unused-exemptions`) |

## Replay

```go
func TestStepMatchesModel(t *testing.T) {
	replay.Run(t, "testdata/counter.vectors.json", func() replay.Harness { return &harness{max: 3} })
}
```

A `Harness` starts from a state, applies operations (`{"op": name, …}`)
and reports its state. Each case is a subtest, and a failure names the
step, the operation, and the model's and the code's states. `replay.Check`
returns the results instead, for checks such as "the vectors catch this
bug" (see `examples/counter`).

**The model as a live oracle.** Committed vectors are a fixed sample, so
`examples/counter` also replays:

- every input: `testdata/counter.all.vectors.json` is core's exhaustive
  set (one case per valid state and operation, proved in core to cover
  every state that keeps the rule), so passing it means `Step` agrees with
  the model on its whole domain;
- fresh inputs on every CI run: the `live-oracle` job builds core's
  executable model at `testdata/CORE_REV`, has it generate 500 cases from
  the run id (`lake exe oracle --seed N`, printed in the log), and runs
  `TestLiveOracle` on them (`TRIBRACH_ORACLE_VECTORS`). It also checks the
  committed exhaustive vectors are still core's (TRG0901).

That is where the guarantee stops: proved on the model, checked on the
code, on every input where the domain is small and on fresh random inputs
elsewhere.

## Conformance

`conformance/` runs the core conformance cases. They are a copy of
`tribrach/tests/conformance` at the commit in `conformance/testdata/CORE_REV`,
and CI checks the copy. `wire` runs two of them in its own tests:
`patterns.json`, whose pattern trees `wire` embeds (`wire/patterns.json`)
and matches with one generic matcher, and `wire.json`, which reads each
input with `Reader` as its schema says and compares what is written back.

Licence: Apache-2.0. Contributions: see [CONTRIBUTING.md](CONTRIBUTING.md).

## Running store plans

`storeplan` reads Tribrach run plans (`tribrach.store-plan.v1`) and store
dialects (`tribrach.store-dialect.v1`), runs a plan through a small driver
interface, writes what it saw (`tribrach.store-run.v1`), and reads the run
back as core does: an outcome per case and an evidence claim. It has no
database code and passes core's `store-plan.json` cases.

Drivers live in their own modules so this one stays free of database
dependencies. `store/postgres` runs plans on PostgreSQL with pgx, a scratch
schema per case and one connection per session:

```sh
cd store/postgres
go run ./cmd/tribrach-run -url "$DATABASE_URL" \
  -dialect stores/postgres/dialect.json -plan stores/postgres/plans/tables.json -out run.json
```

The dialect and plans come from tribrach-data. The command exits 1 when the
run refutes the plan's claim and 2 when it can't say.

## Linter reports as evidence

`tribrach-go claims` turns a migration linter's own JSON report into
evidence claims (`tribrach.evidence.v1`), using the mapping for that tool in
a facets file (`tribrach.store-facets.v1`, such as tribrach-data's
`stores/postgres/facets.json`). Keep running the linter as you do today and
add one step:

```sh
squawk --reporter json migrations/*.sql > squawk.json || true
tribrach-go claims -facets facets.json -tool squawk -version 2.74.0 \
  -report squawk.json -o evidence.json migrations/*.sql
```

There is one claim per facet the linter covers and migration: refuted, with
the linter's message and the safer form, when it flagged that file for that
facet, and tested otherwise. `-strict` exits 1 on a refuted claim. The
`storefacets` package does the reading with no tool-specific code and passes
core's `store-facets.json` cases; its output matches tribrach-data's
`examples/linter-postgres` exactly. `-findings findings.json` also writes
the flagged statements as findings (`tribrach.findings.v1`), one per
mapped finding, each needing a decision, with the facet's safer form as a
remedy.

## Findings and counts

The `findings` package reads findings (`tribrach.findings.v1`) and a
database's counts (`tribrach.finding-counts.v1`) and gives each finding's
verdict by core's rule (`safe`, `blocked`, `needs-decision`, `unknown`); it
passes core's `findings.json` cases. `tribrach-count` runs each finding's
read-only count and sample queries in one read-only transaction and writes
that database's counts:

```sh
cd store/postgres
go run ./cmd/tribrach-count -url "$DATABASE_URL" -database staging \
  -findings parking.findings.json -out staging.counts.json
```

It prints each finding's verdict on that database and exits 1 when one is
blocked, 2 when it can't count (`TRG0801`). Findings with queries for
PostgreSQL come from tribrach-data.


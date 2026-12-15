# wireleaf docs

Per-package reference documentation. The repository [README](../README.md) owns
the quick start, the module layout, and the edge-kind overview; these documents
go deeper — contracts, signatures, and the gotchas of each public surface.

Suggested reading order for a new consumer:

| Doc | Package | What it covers |
| --- | --- | --- |
| [graph.md](graph.md) | `graph` | The typed builder: nodes, wires, edge declaration, `Compile` validation (Finding taxonomy), fetch binds, the `Inputs` declaration a list operation is compiled from, and the `loadertest` conformance harness for fetchers. |
| [loader.md](loader.md) | `loader` | The request-scoped batch loader for side data that is not part of the graph: `New`, the two-phase `Warm`/`Get` contract, and the fetch contract a loader's fetch function owes. |
| [include.md](include.md) | `include`, `include/filters` | The `?include=` engine: parse → resolve → materialize pipeline, the `Hydrate*` facades and the bound `Hydrator` over a `ListFetcher`, `Ctx`, `Ctx.Policies` and the `Ctx.Request` snapshot, list `Inputs` and `ResolveInputs`, the filter model with `FilterOpsFor` and the `include/filters` parsers (`ParseJSON` / `ParseQuery`), fetcher contracts (`FetchByIDs`/`FetchByParents`, the limit+1 probe), byte-exactness guarantees, error taxonomy. |
| [apidoc.md](apidoc.md) | `apidoc` | The OpenAPI 3.1 layer: the IR model and its invariants, the schema DSL and deltas, components (`Build`/`Verify`/`EmitComponents`), include-aware `SchemaFor`, unions, field unions, envelopes, `x-include-paths`, `InputParams` and the two `FilterSyntax` spellings, plus the `crosscheck` and `reflectortest` subpackages. |
| [reflector.md](reflector.md) | `reflector` (module) | The `encoding/json`-faithful Go-struct → IR reflector: entry points, nullability verdicts, positions and the rules a type follows at each, the Go→IR mapping, the `component` tag, errors and flipped nodes, schema methods, the exotica-rejection philosophy, name collisions and overrides, the marshaler check, type substitutes and the built-in table of library types, closed objects. |
| [jsonshape.md](jsonshape.md) | `jsonshape` (module) | How `encoding/json` writes and reads a type: `Field`, `Fields` (the struct fields it writes and reads), `Method`, `Codec`, `CodecOf`, `V2`, the two `encoding/json` implementations and the boundaries of the supported toolchains. |
| [jsonsplice.md](jsonsplice.md) | `jsonsplice` | Order-preserving byte splices over JSON documents: the six functions, byte-level guarantees, strict frame validation. |
| [adapters-huma.md](adapters-huma.md) | `adapters/huma` (module) | The huma v2 bridge: the `API` wiring object with `Bind` / `Bound[W]` (`Get`, `Hydrate`, `List`, `ListQuery`, `Page[W]`), config, the schema-registry bridge, operation helpers, envelope conventions, wiring-time panics vs request-time errors. |

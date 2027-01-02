# authz-bench

In-process comparison of four authorization engines on the same synthetic worlds: a Zanzibar-style ReBAC engine in this repo, OpenFGA, Cedar via `cedar-go`, and OPA/Rego via the OPA Go library. The harness checks that the engines agree, including through an OpenID AuthZEN Authorization API 1.0 Access Evaluation adapter, measures check latency and load cost, plots Drive tuple-scale curves, and shows the new-enemy problem with snapshot tokens.

Go is the host language because OPA is a Go library. An HTTP sidecar would dominate the latency numbers. Cedar results are for `cedar-go` v1.9.6, not the Rust `cedar-policy` crate. OpenFGA results are for `github.com/openfga/openfga` v1.23.1 embedded in-process.

## Quickstart

```bash
go test ./...
make demo
```

`make demo` needs the module cache. After `go mod download` it runs offline.

```text
authz-bench demo (synthetic data, seed=42)
domain     principal  action  resource           rebac  cedar  opa  openfga  oracle
drive      user6      edit    folder:f1          false  false  false false    false
...
codehost   dev6       admin   org0/repo4         true   true   true true     true
...
new-enemy consistency scenario
- bob views d before revoke: allowed=true (expected allow)
- alice revokes bob and writes content: allowed=false (content zookie=3 stale zookie=2)
- check at stale snapshot: allowed=true (new-enemy window: stale ACL still grants bob)
- check at content zookie: allowed=false (snapshot token closes the window)
- check at latest: allowed=false (expected deny)
demo ok
```

`make bench` rewrites `results/bench.json` and the BenchSize SVG charts. `make scale-full` rewrites `results/scale.json` and the tuple-curve charts. `make cover` prints statement coverage (`-coverpkg=./...`). Last local run: 74.3%.

## Architecture

```mermaid
flowchart LR
  gen[Synthetic worlds] --> rebacMap[Tuples + schema]
  gen --> fgaMap[OpenFGA model + tuples]
  gen --> cedarMap[Cedar policies + entities]
  gen --> opaMap[Rego + data]
  rebacMap --> rebac[ReBAC]
  fgaMap --> openfga[OpenFGA]
  cedarMap --> cedar[cedar-go]
  opaMap --> opa[OPA]
  rebac --> authzen[AuthZEN evaluation]
  openfga --> authzen
  cedar --> authzen
  opa --> authzen
  authzen --> diff[Differential harness]
  rebac --> bench[Bench]
  openfga --> bench
  cedar --> bench
  opa --> bench
  bench --> results[results/bench.json]
  results --> charts[SVG charts]
```

| Path | Role |
| --- | --- |
| `internal/rebac` | Tuples, rewrites, Check, Expand, MVCC zookies |
| `internal/fgaauthz` | In-process OpenFGA on SQLite in-memory |
| `internal/authzen` | AuthZEN 1.0 Access Evaluation types, HTTP handler, conformance |
| `internal/domains` | Drive, SaaS, Codehost generators, oracle, mutations |
| `internal/cedarauthz` | One Cedar policy per grant |
| `internal/opaauthz` | Prepared Rego queries |
| `policies/` | Rego sources and OpenFGA models; Cedar policies are generated at load |
| `results/` | Checked-in measurements and charts |

Equivalence is at the decision. Cedar uses entity parents and generated permits. OPA cannot compile recursive rules, so Drive inheritance and nested groups use `graph.reachable`. ReBAC and OpenFGA walk the tuple graph at check time.

## AuthZEN 1.0

`internal/authzen` implements the Access Evaluation information model from [Authorization API 1.0](https://openid.net/specs/authorization-api-1_0.html): required `subject.type`/`id`, `action.name`, and `resource.type`/`id`. `POST /access/v1/evaluation` returns HTTP 200 with `{"decision":false}` on deny. A missing required field is HTTP 400. The conformance runner maps each domain query to one AuthZEN request, sends that request to every engine, and fails on disagreement with the oracle.

Drive resources use type `folder` or `document`. SaaS uses `project`. Codehost uses `repo`. `context.domain` selects the loaded snapshot when present.

`authz-bench authzen` runs the conformance path on BenchSize, seed 42.

## Models

**Drive.** Nested folders, document parent pointers, owner, viewer/editor grants, nested groups. A folder owner can edit descendants. An editor grant implies view.

**SaaS.** Users belong to one tenant. Org admins can view and edit projects in that tenant. Bindings grant view or edit. Suspended users are denied. Cross-tenant checks deny, including when a binding names a project in another tenant.

**Codehost.** Org owners administer every repo in the org. Teams nest. Child team members inherit the parent team's repo grants. Roles are read ⊂ write ⊂ admin.

## Results

Numbers below are from `results/bench.json`: seed 42, Go 1.27.5, 4 CPUs, in-process, BenchSize corpus. Cold is the first pass after load. Warm follows a warmup pass of the same queries. These are not CI timings.

Warm check latency, p50 / p99, microseconds:

| Domain | ReBAC | Cedar | OPA | OpenFGA |
| --- | --- | --- | --- | --- |
| Drive | 19.8 / 106.6 | 33.1 / 197.3 | 624 / 2831 | 9331 / 131216 |
| SaaS | 1.9 / 3.7 | 0.9 / 2.1 | 20.1 / 71.9 | 648 / 1124 |
| Codehost | 1.9 / 3.5 | 9.9 / 21.2 | 105 / 320 | 701 / 1522 |

Throughput, checks/s, same run:

| Domain | ReBAC | Cedar | OPA | OpenFGA |
| --- | --- | --- | --- | --- |
| Drive | 141003 | 66060 | 4043 | 73 |
| SaaS | 1179810 | 1953040 | 90917 | 1443 |
| Codehost | 1158770 | 211840 | 21210 | 1280 |

Load time stayed under 8 ms for ReBAC, Cedar, and OPA on this corpus. OpenFGA load was 6–23 ms because each domain migrates a fresh SQLite schema. Heap after load was a few hundred KB for Drive; Codehost ReBAC and OpenFGA deltas rounded to 0 because the allocation was smaller than GC noise.

![Warm p50 latency](results/charts/latency_p50.svg)
![Warm p99 latency](results/charts/latency_p99.svg)
![Throughput](results/charts/throughput.svg)
![Load time](results/charts/load_ms.svg)
![Drive depth scaling](results/charts/scale_depth.svg)
![Drive document-count scaling](results/charts/scale_docs.svg)

On Drive, ReBAC stayed cheapest at check time because it walks a small in-memory index. Cedar paid for one policy per grant. OPA paid for `graph.reachable` on every check. OpenFGA paid for in-process Check dispatch and SQLite reads; its BenchSize latency is two to three orders of magnitude above the custom ReBAC engine. On SaaS, Cedar was fastest: the model is a handful of permits and a forbid, with no graph walk.

Depth scaling on Drive was noisy at this size. Treat the small scaling charts as a smoke test, not a capacity plan.

## Scale curves

`results/scale.json` is from `make scale-full`: seed 42, Drive tuple targets 1k / 10k / 100k / 500k, folder depth capped at 16, 80 Drive checks per point. Actual tuple counts were 1225, 12274, 122670, and 613288. p99 is one timed pass after load. The p99 chart uses a log y-axis so ReBAC stays visible next to OPA.

| Target tuples | ReBAC p99 | OpenFGA p99 | Cedar p99 | OPA p99 |
| --- | --- | --- | --- | --- |
| 1k | 49 µs | 105 ms | 3.4 ms | 8.2 ms |
| 10k | 79 µs | 123 ms | 7.8 ms | 90 ms |
| 100k | 79 µs | 115 ms | 185 ms | 682 ms |
| 500k | 89 µs | 181 ms | 425 ms | 3.69 s |

| Target tuples | ReBAC heap | Cedar heap | OPA heap | OpenFGA heap delta |
| --- | --- | --- | --- | --- |
| 1k | 0.60 MB | 1.14 MB | 0.60 MB | 0.84 MB |
| 10k | 5.2 MB | 11.2 MB | 4.3 MB | 0 |
| 100k | 69 MB | 112 MB | 42 MB | 0 |
| 500k | 320 MB | 577 MB | 223 MB | 0 |

![Drive tuple-scale p99](results/charts/scale_p99.svg)
![Drive tuple-scale heap](results/charts/scale_heap.svg)

On this Drive curve the custom ReBAC p99 stayed under 90 µs through 613k tuples. Cedar p99 rose with policy and entity count and passed OpenFGA between 10k and 100k tuples. OPA `graph.reachable` grew fastest and reached seconds per check at 500k. OpenFGA p99 stayed near 100–180 ms across the curve: SQLite lookup and in-process RPC overhead dominated, so graph growth did not produce a ReBAC-like microsecond walk. OpenFGA heap deltas after 10k tuples rounded to 0; SQLite pages were not stably visible in `HeapAlloc` after GC. OpenFGA load time did grow, from 68 ms at 1k to 27 s at 500k.

CI runs `authz-bench scale` at 200 and 800 tuples. The 500k point is `make scale-full`.

## Correctness

`go test ./...` runs table-driven ReBAC tests, negative cases (deny by default, cycles, bad zookies, unknown actions, cross-tenant), AuthZEN conformance, OpenFGA integration, a CI-sized scale harness, and a differential harness. Eight BenchSize seeds, 120 queries each, must match the independent oracle. Property tests mutate grants, suspension, and SaaS bindings, including cross-tenant bindings, then require every engine to match the oracle and to deny isolation queries. `FuzzDifferential` keeps a seed corpus for the same invariant.

No disagreements remained after the mapping bugs found during development:

- Folder editor did not inherit parent editor, so a root owner could not edit a descendant document in ReBAC and OPA while Cedar and the oracle allowed it.
- `graph.reachable` omitted vertices that were not keys in the adjacency map, so OPA missed root folders and leaf teams.
- Cedar `LoadSaaS` emitted a permit for a binding whose user and project belonged to different tenants.

## Consistency

Zanzibar §2.2: Alice removes Bob from a folder, then writes new content to a document in that folder. A check that still sees the old ACL lets Bob read the new content.

The ReBAC engine stores tuples by revision. The content write records the revoke zookie. A check at the stale zookie still allows Bob. A check at the content zookie denies him. `make demo` prints that sequence.

Cedar, OPA, and OpenFGA have no zookie in this harness. They evaluate whatever snapshot the caller loaded. If the PIP reloads after the revoke, they deny. If it serves stale entities or data, they have the same new-enemy window. Consistency is the caller's job.

## Tradeoffs

**Expressiveness.** ReBAC and OpenFGA are the natural fit for nested sharing. Cedar is the natural fit for tenant RBAC with forbid. OPA can express both, but graph inheritance has to be written without recursion.

**Auditability.** Cedar policies are readable permits. ReBAC and OpenFGA answers need Expand or a tuple dump. OPA answers need the data document plus the rule trace.

**Analyzability.** Cedar is built for policy analysis. This repo does not run the Cedar analyzer. ReBAC and OpenFGA analysis is graph reachability. Rego analysis is weaker once `graph.reachable` and data-dependent walks enter the policy.

**Operational cost.** All four are in-process here. A real ReBAC or OpenFGA deployment needs a tuple store and consistency tokens. Cedar needs a PIP that materializes entities. OPA needs bundles and a data refresh path. Those costs are outside this benchmark. OpenFGA Check here still goes through the embedded server API, not a raw graph walk.

## Limitations

- In-memory only. No disk-backed production store, RPC, or replication. OpenFGA uses SQLite in-memory because the OpenFGA memory datastore Write scans every existing tuple.
- BenchSize graphs stay small. The scale suite grows Drive only, with folder depth capped at 16.
- `cedar-go`, not Rust Cedar.
- OPA defaults, including the recursion ban.
- Heap deltas on small SaaS/Codehost loads, and on OpenFGA SQLite loads, are noisy.
- GitHub Actions runs tests, `make demo`, AuthZEN conformance, and the small scale harness, not `make bench` or `make scale-full`.
- Search APIs and batch AuthZEN evaluations are not implemented.

## Layout notes

Design notes from before implementation are in `docs/plan.md`. Security reporting is in `SECURITY.md`.

## License

Apache-2.0.

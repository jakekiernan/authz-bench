# authz-bench

In-process comparison of three authorization engines on the same synthetic worlds: a Zanzibar-style ReBAC engine in this repo, Cedar via `cedar-go`, and OPA/Rego via the OPA Go library. The harness checks that the three engines agree, measures check latency and load cost, and shows the new-enemy problem with snapshot tokens.

Go is the host language because OPA is a Go library. An HTTP sidecar would dominate the latency numbers. Cedar results are for `cedar-go` v1.9.6, not the Rust `cedar-policy` crate.

## Quickstart

```bash
go test ./...
make demo
```

`make demo` needs the module cache. After `go mod download` it runs offline.

```text
authz-bench demo (synthetic data, seed=42)
domain     principal  action  resource           rebac  cedar  opa  oracle
drive      user6      edit    folder:f1          false  false  false false
...
codehost   dev6       admin   org0/repo4         true   true   true true
...
new-enemy consistency scenario
- bob views d before revoke: allowed=true (expected allow)
- alice revokes bob and writes content: allowed=false (content zookie=3 stale zookie=2)
- check at stale snapshot: allowed=true (new-enemy window: stale ACL still grants bob)
- check at content zookie: allowed=false (snapshot token closes the window)
- check at latest: allowed=false (expected deny)
demo ok
```

`make bench` rewrites `results/bench.json` and the SVG charts. `make cover` prints statement coverage (`-coverpkg=./...`). Last local run: 76.2%.

## Architecture

```mermaid
flowchart LR
  gen[Synthetic worlds] --> rebacMap[Tuples + schema]
  gen --> cedarMap[Cedar policies + entities]
  gen --> opaMap[Rego + data]
  rebacMap --> rebac[ReBAC]
  cedarMap --> cedar[cedar-go]
  opaMap --> opa[OPA]
  rebac --> diff[Differential harness]
  cedar --> diff
  opa --> diff
  rebac --> bench[Bench]
  cedar --> bench
  opa --> bench
  bench --> results[results/bench.json]
  results --> charts[SVG charts]
```

| Path | Role |
| --- | --- |
| `internal/rebac` | Tuples, rewrites, Check, Expand, MVCC zookies |
| `internal/domains` | Drive, SaaS, Codehost generators and oracle |
| `internal/cedarauthz` | One Cedar policy per grant |
| `internal/opaauthz` | Prepared Rego queries |
| `policies/` | Rego sources; Cedar policies are generated at load |
| `results/` | Checked-in measurements and charts |

Equivalence is at the decision. Cedar uses entity parents and generated permits. OPA cannot compile recursive rules, so Drive inheritance and nested groups use `graph.reachable`. ReBAC walks the tuple graph at check time.

## Models

**Drive.** Nested folders, document parent pointers, owner, viewer/editor grants, nested groups. A folder owner can edit descendants. An editor grant implies view.

**SaaS.** Users belong to one tenant. Org admins can view and edit projects in that tenant. Bindings grant view or edit. Suspended users are denied. Cross-tenant checks deny.

**Codehost.** Org owners administer every repo in the org. Teams nest. Child team members inherit the parent team's repo grants. Roles are read ⊂ write ⊂ admin.

## Results

Numbers below are from `results/bench.json`: seed 42, Go 1.27.5, 4 CPUs, in-process, BenchSize corpus. Cold is the first pass after load. Warm follows a warmup pass of the same queries. These are not CI timings.

Warm check latency, p50 / p99, microseconds:

| Domain | ReBAC | Cedar | OPA |
| --- | --- | --- | --- |
| Drive | 12.6 / 50.7 | 31.2 / 93.3 | 632 / 3044 |
| SaaS | 1.9 / 3.5 | 0.9 / 2.1 | 21.9 / 166 |
| Codehost | 1.9 / 2.9 | 10.0 / 24.7 | 96.4 / 507 |

Throughput, checks/s, same run:

| Domain | ReBAC | Cedar | OPA |
| --- | --- | --- | --- |
| Drive | 111040 | 60060 | 3717 |
| SaaS | 1366567 | 2002843 | 73023 |
| Codehost | 1304343 | 198553 | 17060 |

Load time stayed under 3 ms for every engine on this corpus. Heap after load was a few hundred KB for Drive; SaaS and Codehost ReBAC deltas rounded to 0 because the allocation was smaller than GC noise.

![Warm p50 latency](results/charts/latency_p50.svg)
![Warm p99 latency](results/charts/latency_p99.svg)
![Throughput](results/charts/throughput.svg)
![Load time](results/charts/load_ms.svg)
![Drive depth scaling](results/charts/scale_depth.svg)
![Drive document-count scaling](results/charts/scale_docs.svg)

On Drive, ReBAC stayed cheapest at check time because it walks a small in-memory index. Cedar paid for one policy per grant. OPA paid for `graph.reachable` on every check and was one to two orders of magnitude slower here. On SaaS, Cedar was fastest: the model is a handful of permits and a forbid, with no graph walk.

Depth scaling on Drive was noisy at this size. OPA p50 did not rise monotonically from depth 2 to 8. Treat the scaling charts as a smoke test, not a capacity plan.

## Correctness

`go test ./...` runs table-driven ReBAC tests, negative cases (deny by default, cycles, bad zookies, unknown actions, cross-tenant), and a differential harness. Eight BenchSize seeds, 120 queries each, must match the independent oracle. No disagreements remained after the mapping bugs found during development:

- Folder editor did not inherit parent editor, so a root owner could not edit a descendant document in ReBAC and OPA while Cedar and the oracle allowed it.
- `graph.reachable` omitted vertices that were not keys in the adjacency map, so OPA missed root folders and leaf teams.

## Consistency

Zanzibar §2.2: Alice removes Bob from a folder, then writes new content to a document in that folder. A check that still sees the old ACL lets Bob read the new content.

The ReBAC engine stores tuples by revision. The content write records the revoke zookie. A check at the stale zookie still allows Bob. A check at the content zookie denies him. `make demo` prints that sequence.

Cedar and OPA have no zookie. They evaluate whatever snapshot the caller loaded. If the PIP reloads after the revoke, they deny. If it serves stale entities or data, they have the same new-enemy window. Consistency is the caller's job.

## Tradeoffs

**Expressiveness.** ReBAC is the natural fit for nested sharing. Cedar is the natural fit for tenant RBAC with forbid. OPA can express both, but graph inheritance has to be written without recursion.

**Auditability.** Cedar policies are readable permits. ReBAC answers need Expand or a tuple dump. OPA answers need the data document plus the rule trace.

**Analyzability.** Cedar is built for policy analysis. This repo does not run the Cedar analyzer. ReBAC analysis is graph reachability. Rego analysis is weaker once `graph.reachable` and data-dependent walks enter the policy.

**Operational cost.** All three are in-process here. A real ReBAC deployment needs a tuple store and zookie plumbing. Cedar needs a PIP that materializes entities. OPA needs bundles and a data refresh path. Those costs are outside this benchmark.

## Limitations

- In-memory only. No disk, RPC, or replication.
- Small synthetic graphs. Not a SpiceDB or production OPA capacity test.
- `cedar-go`, not Rust Cedar.
- OPA defaults, including the recursion ban.
- Heap deltas on small SaaS/Codehost loads are noisy.
- GitHub Actions runs tests and `make demo`, not `make bench`.

## Layout notes

Design notes from before implementation are in `docs/plan.md`. Security reporting is in `SECURITY.md`.

## License

Apache-2.0.

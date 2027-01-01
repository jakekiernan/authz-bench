# Contributing

## Setup

Use the Go version in `go.mod`.

```bash
make test
make demo
```

`make demo` must run offline after modules are already in the module cache.

## Changes

- Keep all fixtures synthetic. Do not add employer names, production configs, or real user data.
- If you change a domain model, update the ReBAC schema, Cedar generator, Rego policy, and the independent oracle together.
- Differential tests must stay green. If two engines disagree, fix the mapping or document a real semantic gap; do not weaken the test.
- Run `golangci-lint run ./...` before opening a pull request. Warnings are treated as failures in CI.

## Benchmarks

`make bench` writes `results/bench.json` and regenerates SVG charts. Record hardware in the pull request if you replace checked-in numbers. Do not treat GitHub Actions timings as the published result.

## License

By contributing you agree that your contribution is licensed under Apache-2.0.

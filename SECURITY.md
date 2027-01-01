# Security policy

## Scope

authz-bench is a measurement harness, not a deployed authorization service. The ReBAC engine is in-memory and exists for comparison.

## Reporting

If you find a vulnerability in this repository, open a private security advisory on GitHub or email the repository owner. Do not file a public issue for an unfixed bypass, denial of service, or supply-chain problem.

Include:

- the affected commit
- a minimal reproduction on synthetic data
- the impact (false allow, false deny, crash, or supply chain)

## What this project treats as a security bug

- A Check that allows a principal the model denies
- A Check that fails open on malformed input, unknown actions, or bad snapshot tokens
- Cross-tenant access in the SaaS model
- Unbounded recursion on cyclic groups or folders
- CI or dependency configuration that executes unpinned third-party actions

## Supported versions

Only `main` is supported.

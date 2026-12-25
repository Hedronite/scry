# Changelog

All notable changes to Scry are recorded here. Scry follows [Semantic Versioning](https://semver.org/); while the major version is 0, the documents `scry.status/v0`, `scry.config/v0` and `scry.version/v0` change only additively.

## [0.1.2] - 2026-12-25

Internal Go-TOPS hardening patch release. CLI flags, exit codes (0..8), the closed `scry.status/v0` schema, Vigil projection goldens, the inspect-only depguard fence, and vendored schemas are unchanged and byte-identical.

### Changed

- Graduated `go-tops.yaml` to `enforce: hard` with a canonical empty survivors-only `.go-tops/baseline.json` (`ledger.survivors: {}`, `judged_laws: 31`) and `sbom-sig: { sbom_format: cyclonedx-json, signature: optional }` (`daf8575f`, PR #24); verified 6/6 green on `go-tops-deep` run `51758287182` (coverage 92.83%, `crap.violations: []`, 31/31 required laws allow, 387/390 mutants killed, 3 explained, 0 unexplained).
- Burned down all remaining whole-module mutation survivors from 60 to 0 unexplained (`408453e8`, PR #23), killing gaps with focused contract tests and clean stdlib simplifications (`cmp.Compare`, `min`) and recording 3 provably equivalent boundary mutants in `.go-tops/survivors.yaml`.
- Decomposed the remaining 7 functions over CRAP cap 10 (`hack/mkarchive.run`, `report.Render`, `report.verdict`, `report.Document.ExitCode`, `kube.parseReadyz`, `config.exactKeys`) and covered `wait.RealClock.Sleep` with `testing/synctest` so every function has CRAP <= 10 (`aaf432dc`, PR #22).
- Cleared all 82 non-`G-47` Go-TOPS findings (`aa3beeb4`, PR #21): 31/31 required laws allow, `cmd/scry` coverage 0% to 100%, `//nolint` suppressions 5 to 0 (0 `//tops:ack`), `os.OpenRoot` path confinement, `fakecluster.Fixture` and `kube.ProbeClient` renames (`ProbeClient.nodes` CRAP 4.0, `outfile.Write` CRAP 9.426), and deterministic closed-port and goroutine-teardown test hardening.
- Cleared all 40 `G-47` (`modernize`) findings across 15 files with `classifyTLS` at CRAP 8.0 (`683ac1cd`, PR #20).

## [0.1.1] - 2026-11-25

A consumer that validates documents against a pinned copy of `scry.status/v0` must refresh it before taking this release: documents have new fields.

### Added

- `scry validate --config FILE` checks a config file without contacting any cluster, and `schema/scry.config.v0.json` publishes its shape.
- Every status document carries `valid_for` (`--valid-for SECONDS` on `status` and `wait`, default 120) and `declaration` (the config file's optional `declaration = "sha256:<64 hex>"`, or `null`).

### Fixed

- `status --allow-env-kubeconfig --out PATH` could overwrite the file `$KUBECONFIG` names. Every such file is now refused (exit 8), with symbolic links and unclean paths resolved.
- `wait` exited 2 for a cluster that was ready but RED (for example, no node Ready). It now exits 1, as its help says. `status` is unchanged.

### Changed

- Config key names are now case-sensitive. A file that spelled a key `Alias` or `[[Cluster]]` was accepted before and is now refused (exit 3); with both `alias` and `Alias`, the second silently won.
- CI: `scripts/check-vendor.sh` runs as a `vendor` job. It checks each vendored file against the sha256 in `SOURCE` and against the bytes at the recorded upstream commit. The CI workflow can also be started by hand.

## [0.1.0] - 2026-11-14

First release. Scry is a small, inspect-only command-line tool that answers one question about a Kubernetes or h3s cluster: is it ready, and if not, what is not?

### Commands

- `scry status` observes a cluster once and prints a table, or with `--json` one `scry.status/v0` document. The exit code is the answer: 0 GREEN, 1 YELLOW, 2 RED, 3 config, 4 auth, 5 TLS, 6 transport, 7 internal, 8 usage.
- `scry wait --for=readyz` polls with bounded backoff (500 ms growing 1.5x to a 5 s cap, no jitter) until the cluster is ready or `--timeout` passes. A timeout exits 2 with reason `timeout`.
- `scry version` prints the version and commit; `--json` prints `scry.version/v0`.
- `--quiet` silences stdout and stderr; only a usage error prints one line.

### Inspect-only by construction

- Every request passes a local allowlist of read-only `GET` paths (`/readyz`, `/livez`, `/version`, `/api/v1/nodes`, `/api/v1/nodes/{name}`) with fixed query keys; anything else is refused before the network. No watches, no long-lived connections, no redirects.
- Credentials are limited to client certificates, static bearer tokens and token files. `exec` and `auth-provider` credentials and `insecure-skip-tls-verify` are refused at load.
- The kubeconfig is never implicit: pass `--kubeconfig`, or use `--config` (`scry.config/v0`, TOML) which holds paths, never credentials. A kubeconfig path, server URL, token or file content never appears in output.

### Readiness model

- The API server result is `up`, `down` or `unknown`; a cluster declared `--expected dark` is GREEN when unreachable.
- Node readiness comes from the `Ready` condition (including `Unknown`) and `NetworkUnavailable`. On h3s the node conditions are the real readiness signal, because `/readyz` answers a hard-coded `ok` before authentication.
- A run that cannot be observed (config, auth, TLS, transport) still emits a valid document with `observed: false` and no severity, so no consumer can mistake a failed look for a RED cluster.

### Vigil export

- `scry status --out PATH` also writes the full `scry.status/v0` document atomically (temp file in the same directory, fsync, rename, directory fsync, mode 0644), on exits 0, 1, 2, 4, 5 and 6, never on 3, 7 or 8. A failed write exits 3 with reason `out_write_failed`; if only the final directory fsync fails after the rename, the file is in place, stderr carries a warning and the exit code follows the status result.
- `docs/vigil.md` maps the document to the `scry{}` block of Vigil's summary, with golden pairs checked against a vendored copy of Vigil's schema. One Scry file feeds Vigil one cluster today.
- systemd and launchd timer examples are in `docs/examples/`.

### Release

- Reproducible, CGO-free builds for linux/amd64, linux/arm64 and darwin/arm64 from `hack/release.sh`: pinned Go, `-trimpath`, empty build id, no build date, deterministic archives, `SHA256SUMS`. Rebuilding the tag commit with the pinned Go gives the same bytes on any machine (checked between a Linux runner and a macOS workstation); a different commit or Go version does not. CI builds twice in two directories and fails if any hash differs.
- Release archives carry GitHub build provenance attestations; verify with `gh attestation verify`.
- Performance budgets and numbers are in `docs/performance.md`.

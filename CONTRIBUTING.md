# Contributing to LemonGate

LemonGate adds HTTPS and browser login to native Lemonade. Keep changes focused on that purpose. Bug fixes, documentation and agent-assisted contributions follow the same standards.

## Start a change

1. Fork `Streaming-Tech/lemongate` and branch from its current `master`.
2. Describe the concrete bug or feature. Discuss broad architectural changes before implementing them.
3. Make the smallest complete change, including user-facing documentation and regression coverage where needed.
4. Review your diff, clean up commits and open a PR against `master` using the template.

## Code conventions

| Area | Expectations |
| --- | --- |
| Go | Standard library first; `gofmt`, explicit errors, bounded I/O and correct resource cleanup. Keep CLI, runtime configuration and adapter responsibilities separate. |
| Browser UI | Plain JavaScript/CSS using the existing shadow-root menu and dialog styles. Use semantic controls, keyboard access and responsive layouts. Treat server/user data as text, not HTML. |
| Shell | Bash with quoted variables, clear errors and safe repeatable install/upgrade behaviour. Preserve state and provide recovery for failed changes. |
| Python | Standard-library scripts, explicit subprocess failures, disposable synthetic fixtures and reliable cleanup. |
| Documentation | UK English, UTF-8, LF, short task-based guides and copyable examples. Keep each prose paragraph on one physical line. Browser certificate download is the primary trust workflow. |

Keep secrets and private state out of source and output. Authentication/routing changes must preserve both API prefixes, browser-only administrative routes, same-origin checks and certificate/key isolation. Do not add packages, framework layers or fallback behaviour without a concrete need; review dependencies and keep lockfiles deliberate.

## Tools and checks

Use the Go version declared in `go.mod`, Node.js 20+, Python 3, Bash and GNU Make. Website dependencies are pinned in `website/package-lock.json`:

```bash
npm --prefix website ci --ignore-scripts
make fmt
make lint
make test
make docs
```

| Command | Purpose |
| --- | --- |
| `make fmt` | Format first-party Go source. Follow existing formatting for other languages. |
| `make lint` | Go formatting/vet; UTF-8/LF/whitespace checks; Bash, Python and non-JSX JavaScript syntax; JSON parsing. |
| `make test` | Go race tests, installer/client-setup fixtures, API Console/connection recipes and release-version guards. |
| `make docs` | Docusaurus production build with broken links/anchors treated as errors; also compiles JSX/CSS. |
| `make check` | All checks above except automatic formatting. |
| `make integration` | Real AuthCrunch/LemonGate authentication and routing checks using supplied binaries. |

`make lint` is a lightweight baseline, not a full ESLint, ShellCheck or Python style analyser. Review readability and behaviour too. Run focused tests while developing and the relevant complete checks before review. CI runs lint/tests for PRs, the docs build for documentation/site changes, and real runtime integration before publishing releases.

For authentication, certificate or routing changes, use the existing integration suite with three absolute binary paths:

```bash
export LEMONGATE_BINARY_TEST=/absolute/path/to/lemongate
export LEMONGATE_ADAPTER_TEST=/absolute/path/to/lemongate-adapter
export LEMONGATE_AUTHCRUNCH_TEST=/absolute/path/to/authcrunch
make integration
```

Use the pinned AuthCrunch version/checksums in `scripts/release-build.sh`; do not substitute a moving binary. The fixtures use temporary synthetic credentials and loopback services. OIDC coverage additionally uses `scripts/integration_oidc.py` with `LEMONGATE_OIDC_FIXTURE_TEST`; metrics collection has `scripts/test-monitoring.py` and requires an isolated Docker environment. Do not run tests against a real deployment or its credentials.

## Commits and PRs

A commit should express one thought: a bug fix, a feature or a coherent refactor. Include its necessary tests and docs. Use a short capitalised imperative subject, with a brief explanation of why when useful. Avoid vague messages, Conventional Commits prefixes and agent-attribution trailers.

Before requesting review, squash development fixups into their owning commits. Multiple logical commits are welcome; unrelated changes belong in separate PRs. Keep normal PRs small enough to review in one sitting. PR #1 is a one-off scope exception, not a pattern for future contributions.

You may consolidate your own PR branch, coordinating first if others use it. Do not rewrite other people’s commits or `master`; use `--force-with-lease` rather than an unguarded force push when rewriting an authorised PR branch.

Use [the PR template](.github/pull_request_template.md). Make the problem and user-visible result clear at a glance, then list only material compatibility or configuration changes. Link an issue when applicable. Do not fill the body with test results, implementation chronology or agent activity. CI exposes check results; discuss additional evidence separately if needed.

## Versions and releases

Only **Streaming-Tech organisation members** may bump `VERSION`. External contributors and agents whose accounts are not members leave it unchanged; an organisation developer decides the release bump. Do not infer membership merely from write access or being asked to contribute.

Organisation developers follow [Publish a release](docs/releases.md). A reviewed `VERSION` change merged into `master` triggers publication; documentation-only edits normally leave it unchanged. Repository permissions and maintainer review remain authoritative: these written rules do not grant release access.

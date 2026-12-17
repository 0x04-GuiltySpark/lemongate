# Contributing with an agent

Read [CONTRIBUTING.md](CONTRIBUTING.md) before changing code or preparing a PR. These rules apply to all contributors and coding agents; they grant no permission to publish, merge or operate someone’s deployment.

## Project boundaries

- Target `master`. Work in a feature branch in your fork and open a PR against `Streaming-Tech/lemongate`.
- Keep LemonGate a narrow HTTPS/browser-login proxy for native Lemonade. Lemonade validates regular and admin API keys; do not replace that policy with a second client-key system.
- Keep administration, the connection wizard and connection metadata behind browser authentication. Only the fixed public CA certificate download may be unauthenticated; never expose private keys or a directory listing. API-key clients may use inference, discovery, read-only statistics and metrics; they must not gain model-management or server-configuration access.
- Never commit credentials, CA private keys, runtime state or private logs. Use synthetic state for tests. Preserve existing users, credentials and CA trust during upgrades.
- Document browser CA download through **Connect a harness** as the normal setup. Shell export belongs in troubleshooting as an optional fallback.

## Development and delivery

- Follow the code conventions and check matrix in CONTRIBUTING.md. Run `make fmt`, `make lint` and the tests covering the change. Run `make docs` for documentation/site edits; use the existing runtime integration suite for authentication/routing changes.
- Preserve unrelated edits. Prefer the standard library and existing UI patterns; explain and review any new dependency before adding it.
- Add behaviour-focused regression tests for meaningful bugs and security boundaries, not assertions that merely repeat implementation details.
- Keep PRs small and cohesive. Before review, squash fixups into logical commits: one thought per commit, with its tests and necessary documentation. Do not leave a trail of typo fixes or review-fix commits.
- Rewrite only your own PR branch when authorised, coordinate with other contributors, and push with an explicit `--force-with-lease`. Never rewrite `master` or another contributor’s history.
- Use the [PR template](.github/pull_request_template.md): describe the problem, resulting behaviour and relevant compatibility changes. Omit test-pass inventories, agent narration and conversational history. Report checks separately when requested.

## Release authority

Only developers who are members of the **Streaming-Tech GitHub organisation** may change `VERSION` or prepare a release bump. This includes the account used by an agent: acting for a member does not itself establish membership. If membership cannot be established, leave `VERSION` unchanged and ask an organisation maintainer to handle the release.

Authorised members follow [the release guide](docs/releases.md): edit the single `VERSION` value to a newer `vMAJOR.MINOR.PATCH` in the PR. Merging that change to `master` triggers testing, tagging and publication. Other contributors submit their application changes without a bump; documentation-only changes normally need none. Do not create or push release tags manually, publish a release, or merge a PR without the relevant authority.

# Publish a release

**Only Streaming-Tech organisation members may bump `VERSION`.** External contributors leave it unchanged and ask an organisation developer to prepare the release.

`VERSION` is the release control. It contains one value: `vMAJOR.MINOR.PATCH`.

## Release through a PR

1. Include a `VERSION` bump with application changes: Go, embedded JavaScript/CSS, installer or packaging changes.
2. Merge the reviewed PR into `master`.
3. The **Release** workflow tests that merged commit, creates its version tag and publishes the GitHub downloads and tagged GHCR image. It also updates the `latest` image. Downloads include `setup-client.py` for the wizard’s per-user CA setup, with its checksum in `SHA256SUMS`.

Documentation-only PRs can leave `VERSION` unchanged; they publish the website without creating an application release. For a feature use a minor bump, for a compatible fix use a patch bump. Rebase and choose a newer value if another release lands first.

No manual tag push or personal access token is required. The workflow uses the repository’s `GITHUB_TOKEN` with contents/package write permissions and runs only in `Streaming-Tech/lemongate` on `master`.

## Check or retry

Open **Actions → Release**. A failed test stops publication. For a failure before publication, fix the cause and rerun the failed job; **Run workflow** on `master` is also available. Existing tags must point to the same commit. Existing releases are never overwritten automatically; inspect any partially published draft/images before retrying.

Tags and published releases are immutable history for this process. Make later fixes through a new PR and version bump.

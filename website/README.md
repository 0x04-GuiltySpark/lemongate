# Documentation website

Docusaurus builds the feature homepage and the existing Markdown in `../docs`. Keep guide content there; do not duplicate it in this directory.

## Local development

Use Node.js 20 or newer:

```bash
cd website
npm ci --ignore-scripts
npm start -- --host 127.0.0.1
```

Production verification:

```bash
npm run build
npm run serve -- --host 127.0.0.1
```

Open the printed URL with `/lemongate/`. Broken documentation links fail the build. Keep dependencies pinned and update `package-lock.json` deliberately.

## Enable GitHub Pages

After these files are reviewed and pushed to `Streaming-Tech/lemongate`:

1. Open **Settings → Pages**.
2. Under **Build and deployment → Source**, choose **GitHub Actions**.
3. Leave **Custom domain** empty.
4. Under **Settings → Actions → General**, allow the official `actions/upload-pages-artifact`, `actions/upload-artifact` and `actions/deploy-pages` actions if your organisation restricts actions.
5. Check **Settings → Environments → github-pages** permits deployments from `master` (and approve any protection rules you intentionally use).
6. Open **Actions → Documentation → Run workflow**, select `master` and run it. Later documentation changes on `master` deploy automatically; pull requests only build.

The deployment job links to **https://Streaming-Tech.github.io/lemongate/**. No `gh-pages` branch, custom domain, deploy key or personal access token is needed; the workflow uses `GITHUB_TOKEN` and the Pages OIDC permission. An organisation policy may need an administrator to allow Pages or the workflow’s job permissions.

## Repository transfer

The owner, module path, release checks, image source label, installer and release workflow target `Streaming-Tech/lemongate`. After the transfer, verify that `ghcr.io/streaming-tech/lemongate` is public and the repository has Actions write access to that package. GitHub repository transfer does not by itself publish a container at the new image namespace; the first authorised new release does that. Existing installations can upgrade with the installer from the new repository.

#!/usr/bin/env bash
set -euo pipefail

# AuthCrunch v1.7.0; official release SHA-256 values, not a moving tag.
version=${1:-$(bash "$(dirname -- "${BASH_SOURCE[0]}")/check-version.sh" "$(dirname -- "${BASH_SOURCE[0]}")/../VERSION")}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || {
    echo 'Expected a vMAJOR.MINOR.PATCH version' >&2
    exit 1
}
export GOTOOLCHAIN=local
export CGO_ENABLED=0
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"
mkdir -p dist/downloads
cp scripts/setup-client.py dist/setup-client.py
for arch in amd64 arm64; do
    case "$arch" in
    amd64) checksum=9e6f598cb87051b2879ade09f7b554741246335265994c893e85e9eb0a5a1a38 ;;
    arm64) checksum=09730ea6de2f722a6cb1e750af78129d419e075c64ac725b60d316eb8d249ba5 ;;
    esac
    archive="dist/downloads/authcrunch_1.7.0_linux_${arch}.tar.gz"
    if [[ ! -f "$archive" ]]; then
        curl --fail --silent --show-error --location --proto '=https' --tlsv1.2 \
            "https://github.com/greenpau/caddy-security/releases/download/v1.7.0/authcrunch_1.7.0_linux_${arch}.tar.gz" -o "$archive"
    fi
    printf '%s  %s\n' "$checksum" "$archive" | sha256sum --check --status
    bundle="dist/lemongate_${version#v}_linux_${arch}"
    mkdir -p "$bundle/bin" "$bundle/licenses"
    GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w -X main.version=$version" -o "$bundle/bin/lemongate" ./cmd/lemongate
    GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w -X main.version=$version" -o "$bundle/bin/lemongate-adapter" ./cmd/adapter
    # Only selected regular files are copied; archive links and paths are never extracted.
    python3 - "$archive" "$bundle" <<'PY'
import pathlib
import sys
import tarfile

archive, bundle = sys.argv[1:]
with tarfile.open(archive, 'r:gz') as source:
    for source_name, destination in [('bin/authcrunch', 'bin/authcrunch'), ('LICENSE', 'licenses/AuthCrunch-LICENSE')]:
        candidates = [m for m in source.getmembers() if m.name.lstrip('./') == source_name]
        if len(candidates) != 1 or not candidates[0].isfile():
            raise SystemExit(f'Expected one regular archive member: {source_name}')
        member = candidates[0]
        if member.size > 150 * 1024 * 1024:
            raise SystemExit('Unexpected archive member size')
        output = pathlib.Path(bundle, destination)
        stream = source.extractfile(member)
        if stream is None:
            raise SystemExit('Missing member contents')
        with stream, output.open('wb') as target:
            while block := stream.read(1024 * 1024):
                target.write(block)
PY
    chmod 0755 "$bundle/bin/"*
    cp README.md "$bundle/README.md"
    cp install.sh "$bundle/install.sh"
    cp scripts/setup-client.py "$bundle/setup-client.py"
    cp LICENSE "$bundle/licenses/LemonGate-LICENSE"
    cp -R third_party "$bundle/licenses/third_party"
    cp -R docs "$bundle/docs"
    printf 'LemonGate %s\nAuthCrunch 1.7.0\nPlatform linux/%s\n' "$version" "$arch" >"$bundle/VERSION"
    tar -C dist -czf "${bundle}.tar.gz" "$(basename "$bundle")"
done
(cd dist && sha256sum lemongate_*.tar.gz setup-client.py >SHA256SUMS)
echo 'Release bundles prepared in dist/'

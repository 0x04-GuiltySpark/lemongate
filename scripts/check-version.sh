#!/usr/bin/env bash
set -euo pipefail
version=$(cat "${1:-VERSION}")
[[ $version =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || {
    echo 'VERSION must contain vMAJOR.MINOR.PATCH, without leading zeroes.' >&2
    exit 1
}
printf '%s\n' "$version"

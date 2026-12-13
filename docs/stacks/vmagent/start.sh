#!/bin/sh
set -eu
set --
while IFS= read -r arg || [ -n "$arg" ]; do
    set -- "$@" "$arg"
done </config/args
exec /vmagent-prod "$@"

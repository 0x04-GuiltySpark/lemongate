#!/usr/bin/env bash
# shellcheck disable=SC2030,SC2031,SC2032
# Cases intentionally isolate variables in subshells; sudo is a first-party mock.
# Isolated installer contract checks: no real sudo, package install or service calls.
set -euo pipefail
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT

# A first-party CLI fixture represents release executables. Actual managed-secret
# handling and authentication are covered by Go and AuthCrunch integration tests.
cat >"$scratch/fixture-cli" <<'CLI'
#!/usr/bin/env bash
set -euo pipefail
operation=$1; shift
state= port=8443 admin= password= origin= aliases=()
while (($#)); do
 case $1 in
  --state) state=$2; shift 2 ;;
  --admin-key-file) admin=$2; shift 2 ;;
  --password-file) password=$2; shift 2 ;;
  --port) port=$2; shift 2 ;;
  --origin) origin=$2; shift 2 ;;
  --alias) aliases+=("$2"); shift 2 ;;
  --managed-secrets) shift ;;
  *) exit 2 ;;
 esac
done
case $operation in
 init)
  [[ ! -e $state/config.json ]]
  mkdir -p "$state/credentials"
  cp "$admin" "$state/credentials/admin"
  [[ -s $password ]]
  alias_json=$(printf '%s\n' "${aliases[@]}" | jq -R . | jq -s .)
  jq -n --arg origin "${origin:-https://fixture:$port}" --arg admin "$state/credentials/admin" --argjson aliases "$alias_json" \
   '{origin:$origin,aliases:$aliases,admin_key_file:$admin,password_hash:"fixture-hash",tls:"internal"}' > "$state/config.json" ;;
 origins) jq -r '[.origin]+(.aliases//[]) | join(",")' "$state/config.json" ;;
 export-ca) printf 'fixture-public-ca\n' ;;
 *) exit 3 ;;
esac
CLI
chmod +x "$scratch/fixture-cli"

fixture() {
    # shellcheck source=install.sh
    source "$root/install.sh"
    fixture_root=$(mktemp -d "$scratch/case.XXXXXXXX")
    HOME=$fixture_root/home
    mkdir -p "$HOME" "$fixture_root/native" "$fixture_root/mock-containers" "$fixture_root/mock-state"
    base=$HOME/.local/share/lemongate
    config_home=$HOME/.config/lemongate
    unit_file=$HOME/.config/systemd/user/lemongate.service
    native_config=$fixture_root/native/config.json
    native_keys=$fixture_root/native/keys.env
    native_dropin=$fixture_root/native/unit/90-lemongate.conf
    work=$fixture_root/work
    mkdir -p "$work" "$base/backups"
    events=$fixture_root/events
    : >"$events"
    arch=amd64 package_manager=dnf method='' existing=false
    success=false native_changed=false started_new=false gateway_stopped=false
    backup='' old_container='' stage=''
    mock_podman=true mock_package=true mock_unit=true mock_ready=true mock_bad_checksum=false mock_clone_fail=false
    version=v0.4.0 server_name=fixture port=9443
    api_key=regular-key-fixture-12345 admin_key=admin-key-fixture-12345 browser_password=browser-password-fixture-12345
    mock_state=$fixture_root/mock-state
    prepare_bundle
}

prepare_bundle() {
    local folder=$fixture_root/release/lemongate_0.4.0_linux_amd64
    mkdir -p "$folder/bin" "$folder/licenses"
    cp "$scratch/fixture-cli" "$folder/bin/lemongate"
    cp "$scratch/fixture-cli" "$folder/bin/lemongate-adapter"
    cp "$scratch/fixture-cli" "$folder/bin/authcrunch"
    printf 'fixture licence\n' >"$folder/licenses/LICENSE"
    tar -czf "$fixture_root/bundle.tar.gz" -C "$fixture_root/release" "$(basename "$folder")"
    mock_checksum=$(sha256sum "$fixture_root/bundle.tar.gz")
    mock_checksum=${mock_checksum%% *}
}

# Mocks are functions visible to sourced installer functions. Calls remain bounded
# to the private fixture tree; sudo never elevates or invokes the real sudo tool.
command() {
    if [[ ${1:-} == -v && ${2:-} == podman && $mock_podman == false ]]; then return 1; fi
    if [[ ${1:-} == -v ]]; then
        type -t "$2" >/dev/null || return 1
        printf "/fixture/bin/%s\n" "$2"
    else "$@"; fi
}
id() { if [[ $1 == -u ]]; then printf '1000\n'; else printf 'fixture\n'; fi; }
uname() { if [[ $1 == -s ]]; then printf 'Linux\n'; else printf 'x86_64\n'; fi; }
rpm() { "$mock_package"; }
dnf() {
    printf 'package %s\n' "$*" >>"$events"
    if [[ ${1:-} == install ]]; then mock_podman=true; fi
}
systemctl() {
    printf 'service %s\n' "$*" >>"$events"
    case "$*" in
    *show-environment*) return 0 ;;
    *'-p LoadState'*) if "$mock_unit"; then printf 'loaded\n'; else printf 'not-found\n'; fi ;;
    *'-p User'*) printf 'lemonade\n' ;;
    *'-p StateDirectory'*) printf 'lemonade\n' ;;
    *'-p ExecStart'*) printf '{ path=/usr/bin/lemond ; argv[]=/usr/bin/lemond ; }\n' ;;
    *'-p Environment'*) printf '\n' ;;
    *'enable --now lemongate.service'*)
        if [[ $method == podman ]]; then printf 'running\n' >"$fixture_root/running"; fi
        return 0
        ;;
    esac
}
loginctl() { printf 'linger %s\n' "$*" >>"$events"; }
sudo() {
    printf 'sudo %s\n' "$*" >>"$events"
    case $1 in
    -v) return 0 ;;
    dnf)
        shift
        dnf "$@"
        ;;
    systemctl)
        shift
        systemctl "$@"
        ;;
    loginctl)
        shift
        loginctl "$@"
        ;;
    install)
        shift
        local -a args=()
        while (($#)); do
            if [[ $1 == -o || $1 == -g ]]; then shift 2; else
                args+=("$1")
                shift
            fi
        done
        install "${args[@]}"
        ;;
    mktemp | test | cat | cp | mv | rm)
        local cmd=$1
        shift
        "$cmd" "$@"
        ;;
    *)
        printf 'Unexpected sudo operation\n' >&2
        return 99
        ;;
    esac
}
curl() {
    local url='' output='' config=false arg
    while (($#)); do
        arg=$1
        shift
        case $arg in
        -o)
            output=$1
            shift
            ;;
        --config)
            [[ $1 == - ]]
            config=true
            shift
            ;;
        https://* | http://*) url=$arg ;;
        esac
    done
    if [[ $url == https://api.github.com/* ]]; then
        printf '{"tag_name":"v0.4.0"}\n' >"$output"
    elif [[ $url == */SHA256SUMS ]]; then
        if "$mock_bad_checksum"; then
            printf '%064d  lemongate_0.4.0_linux_amd64.tar.gz\n' 0 >"$output"
        else printf '%s  lemongate_0.4.0_linux_amd64.tar.gz\n' "$mock_checksum" >"$output"; fi
    elif [[ $url == *.tar.gz ]]; then
        cp "$fixture_root/bundle.tar.gz" "$output"
    elif [[ $url == http://127.0.0.1:13305/* ]]; then
        if ! "$mock_ready"; then
            printf '503'
            return
        fi
        if "$config"; then
            local secret
            secret=$(cat)
            [[ $secret == *'header = "Authorization: Bearer '* ]] || return 98
            printf '200'
        else printf '401'; fi
    elif [[ $url == */ping/ ]]; then
        "$mock_ready" || return 7
        printf '{"status":"ok"}\n'
    else
        printf 'Unexpected mock URL: %s\n' "$url" >&2
        return 97
    fi
}
sleep() { :; }
podman() {
    printf 'podman %s\n' "$*" >>"$events"
    local operation=$1
    shift
    case $operation in
    info | pull | update | start | stop | volume)
        if [[ $operation == volume && ${1:-} == export ]]; then tar -cpf "$3" -C "$mock_state" .; fi
        ;;
    container)
        case $1 in
        exists) [[ -f $fixture_root/mock-containers/$2 ]] ;;
        clone)
            [[ ${2:-} == --help ]] && return 0
            "$mock_clone_fail" && return 42
            cp "$fixture_root/mock-containers/$2" "$fixture_root/mock-containers/$3"
            printf '%s\n' "$4" >"$fixture_root/image"
            ;;
        esac
        ;;
    inspect) cat "$fixture_root/inspect.json" ;;
    run)
        local -a argv=("$@") cli_args=()
        local i state_flag=false
        for ((i = 0; i < ${#argv[@]}; i++)); do
            if [[ ${argv[i]} == init || ${argv[i]} == origins ]]; then
                cli_args=("${argv[@]:i}")
                state_flag=true
                break
            fi
        done
        "$state_flag" || return 92
        for ((i = 0; i < ${#cli_args[@]}; i++)); do
            case ${cli_args[i]} in /setup/admin-key) cli_args[i]=$work/admin-key ;; /setup/browser-password) cli_args[i]=$work/browser-password ;; esac
        done
        "$scratch/fixture-cli" "${cli_args[@]}" --state "$mock_state"
        ;;
    create) touch "$fixture_root/mock-containers/lemongate" ;;
    cp)
        local source=${1#*:}
        source=${source#/state/}
        cp "$mock_state/$source" "$2"
        ;;
    exec) printf 'fixture-public-ca\n' ;;
    rename) mv "$fixture_root/mock-containers/$1" "$fixture_root/mock-containers/$2" ;;
    rm) rm -f "$fixture_root/mock-containers/lemongate" ;;
    *)
        printf 'Unexpected podman operation: %s\n' "$operation" >&2
        return 91
        ;;
    esac
}

assert_no_secrets_in_events() {
    if grep -qE 'regular-key-fixture|admin-key-fixture|browser-password-fixture' "$events"; then return 1; fi
}

case_binary() (
    fixture
    method=binary
    stage_release
    backup_installation
    initialise_state
    read_origins
    printf '{"custom":"preserved","allowed_origins":"https://old.test:8443,*"}\n' >"$native_config"
    printf 'HF_TOKEN=keep-fixture\nLEMONADE_ALLOWED_ORIGINS=*\n' >"$native_keys"
    configure_native
    start_gateway
    finish_install
    [[ $(cat "$config_home/install-method") == binary ]]
    [[ $(readlink -f "$base/current") == "$release_path" ]]
    jq -e '.custom == "preserved" and .host == "127.0.0.1" and .port == 13305 and (.allowed_origins | contains("https://fixture:9443")) and (.allowed_origins | contains("*") | not)' "$native_config" >/dev/null
    grep -q HF_TOKEN=keep-fixture "$native_keys"
    if grep -q LEMONADE_ALLOWED_ORIGINS "$native_keys"; then exit 1; fi
    grep -q 'run --state' "$unit_file"
    grep -q 'linger enable-linger fixture' "$events"
    assert_no_secrets_in_events
    # Same-version reinstall takes a new bundle but retains the exact state.
    cp "$base/state/config.json" "$fixture_root/original-config"
    old_release=$release_path
    existing=true
    native_changed=false
    started_new=false
    stage_release
    backup_installation
    read_origins
    start_gateway
    finish_install
    [[ $old_release != "$release_path" ]]
    cmp "$base/state/config.json" "$fixture_root/original-config"
    tar -tf "$backup/state.tar" >/dev/null
    printf 'PASS binary install and same-version reinstall\n'
)

case_podman() (
    fixture
    method=podman
    stage_release
    backup_installation
    initialise_state
    read_origins
    configure_native
    start_gateway
    finish_install
    assert_no_secrets_in_events
    # Adopt an existing named container, including extra external-secret mounts.
    jq -n '[{Image:"sha256:fixture-previous",HostConfig:{NetworkMode:"host"},Config:{Cmd:["run"]},State:{Running:true},Mounts:[{Destination:"/state",Type:"volume",Name:"custom-state"},{Destination:"/secrets",Type:"bind",Source:"/fixture/secrets"}]}]' >"$fixture_root/inspect.json"
    existing=true
    native_changed=false
    started_new=false
    cp "$mock_state/config.json" "$fixture_root/original-config"
    stage_release
    backup_installation
    read_origins
    start_gateway
    finish_install
    [[ -n $old_container && -f $fixture_root/mock-containers/$old_container ]]
    cmp "$mock_state/config.json" "$fixture_root/original-config"
    jq -e '.[0].Mounts | length == 2' "$backup/container.json" >/dev/null
    grep -q 'container clone' "$events"
    printf 'PASS Podman install and existing container upgrade\n'
)

case_selection() (
    fixture
    mock_podman=false
    choose_method
    [[ $method == podman ]]
    grep -q 'package install -y podman' "$events"
    method='' arch=arm64
    choose_method
    [[ $method == binary ]]
    method=binary existing=true arch=amd64
    choose_method
    [[ $method == binary ]]
    printf 'PASS method selection and retention\n'
)

case_missing_native() (
    fixture
    mock_package=false
    if (preflight) >"$work/output" 2>&1; then exit 1; fi
    grep -q 'not Snap' "$work/output"
    if grep -q '^sudo ' "$events"; then exit 1; fi
    printf 'PASS missing native package fails before sudo\n'
)

case_checksum() (
    fixture
    method=binary mock_bad_checksum=true
    if (stage_release) >"$work/output" 2>&1; then exit 1; fi
    [[ ! -e $base/current && ! -e $base/state/config.json ]]
    grep -q 'checksum mismatch' "$work/output"
    printf 'PASS checksum failure before execution\n'
)

case_native_rollback() (
    fixture
    method=binary
    stage_release
    backup_installation
    printf '{"custom":"original"}\n' >"$native_config"
    printf 'ORIGINAL=fixture\n' >"$native_keys"
    cp "$native_config" "$fixture_root/expected-config"
    cp "$native_keys" "$fixture_root/expected-keys"
    origins=https://fixture:9443 mock_ready=false
    if (
        trap on_exit EXIT
        configure_native
    ) >"$fixture_root/failure" 2>&1; then exit 1; fi
    cmp "$native_config" "$fixture_root/expected-config"
    cmp "$native_keys" "$fixture_root/expected-keys"
    [[ ! -e $native_dropin ]]
    printf 'PASS native failure restores prior files\n'
)

case_prompts() (
    fixture
    local_index=0
    answers=("" 9443 short regular-key-fixture-12345 admin-key-fixture-12345 browser-password-fixture-12345 browser-password-fixture-12345 y)
    # A read fixture keeps prompt I/O separate from a piped installer body.
    # shellcheck disable=SC2317
    read() {
        local read_target=${!#}
        ((local_index < ${#answers[@]})) || return 1
        printf -v "$read_target" '%s' "${answers[local_index]}"
        local_index=$((local_index + 1))
    }
    exec 3>/dev/null
    collect_settings
    [[ $port == 9443 && $api_key == regular-key-fixture-12345 && $local_index == 8 ]]
    if grep -q '^sudo ' "$events"; then exit 1; fi
    printf 'PASS prompts validate secrets before sudo\n'
)

case_missing_unit() (
    fixture
    mock_unit=false
    if (preflight) >"$work/output" 2>&1; then exit 1; fi
    grep -q 'unit is missing' "$work/output"
    if grep -q '^sudo ' "$events"; then exit 1; fi
    printf 'PASS missing native unit fails before sudo\n'
)

case_clone_failure() (
    fixture
    method=podman
    stage_release
    backup_installation
    initialise_state
    read_origins
    jq -n '[{Image:"sha256:fixture-previous",HostConfig:{NetworkMode:"host"},Config:{Cmd:["run"]},State:{Running:true},Mounts:[{Destination:"/state",Type:"volume",Name:"custom-state"}]}]' >"$fixture_root/inspect.json"
    existing=true mock_clone_fail=true
    backup_installation
    cp "$mock_state/config.json" "$fixture_root/original-config"
    set +e
    (
        set -e
        trap on_exit EXIT
        start_gateway
    ) >"$fixture_root/failure" 2>&1
    code=$?
    set -e
    [[ $code != 0 && -f $fixture_root/mock-containers/lemongate ]]
    cmp "$mock_state/config.json" "$fixture_root/original-config"
    grep -q 'podman start lemongate' "$events"
    printf 'PASS clone failure restores the original container\n'
)

case_binary
case_podman
case_selection
case_missing_native
case_checksum
case_native_rollback
case_prompts
case_missing_unit
case_clone_failure

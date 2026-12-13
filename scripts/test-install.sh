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
    gateway_home=$HOME
    base=$HOME/.local/share/lemongate
    backup_root=$base/backups
    release_root=$base/releases
    bundle_link=$base/current
    config_home=$HOME/.config/lemongate
    unit_file=$HOME/.config/systemd/user/lemongate.service
    native_config=$fixture_root/native/config.json
    native_keys=$fixture_root/native/keys.env
    native_dropin=$fixture_root/native/unit/90-lemongate.conf
    work=$fixture_root/work
    mkdir -p "$work" "$base/backups" "$config_home"
    events=$fixture_root/events
    : >"$events"
    arch=amd64 package_manager=dnf method='' existing=false migrating=false legacy_user='' fresh=false
    success=false native_changed=false started_new=false gateway_stopped=false
    backup='' old_container='' stage=''
    mock_podman=true mock_package=true mock_unit=true mock_ready=true mock_bad_checksum=false mock_create_fail=false
    mock_manager_running=true mock_account_exists=true mock_export_failure=false
    mock_network=host
    setup=''
    as_account() {
        local account=$1 account_home=$2
        shift 2
        printf 'as %s %s\n' "$account" "$*" >>"$events"
        [[ $account_home == "$gateway_home" || $account_home == "${legacy_home:-}" ]]
        "$@"
    }
    root_do() { sudo "$@"; }
    prepare_subids() { printf 'subids lemongate\n' >>"$events"; }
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
id() { if [[ $1 == -u ]]; then
    if [[ ${2:-} == lemongate ]]; then printf '1001\n'; elif [[ -n ${2:-} ]]; then printf '1000\n'; else printf '0\n'; fi
else printf 'fixture\n'; fi; }
getent() {
    if [[ ${2:-} == lemongate ]]; then
        "$mock_account_exists" || return 2
        printf 'lemongate:x:1001:1001::%s:/usr/sbin/nologin\n' "$gateway_home"
    else printf 'previous:x:1000:1000::%s:/bin/bash\n' "$legacy_home"; fi
}
uname() { if [[ $1 == -s ]]; then printf 'Linux\n'; else printf 'x86_64\n'; fi; }
rpm() { "$mock_package"; }
dnf() {
    printf 'package %s\n' "$*" >>"$events"
    if [[ ${1:-} == install ]]; then mock_podman=true; fi
}
systemctl() {
    printf 'service %s\n' "$*" >>"$events"
    case "$*" in
    *show-environment*)
        if ! "$mock_manager_running"; then
            printf 'fixture: user manager unavailable\n' >&2
            return 1
        fi
        return 0
        ;;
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
ps() { :; }
loginctl() {
    printf 'linger %s\n' "$*" >>"$events"
}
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
    useradd) mock_account_exists=true ;;
    chown | chmod | usermod) return 0 ;;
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
        if ! "$mock_ready"; then
            printf 'fixture: HTTPS connection refused\n' >&2
            return 7
        fi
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
        if [[ $operation == volume ]]; then
            case ${1:-} in
            export) tar -cpf - -C "$mock_state" . ;;
            import) tar -xpf - -C "$mock_state" ;;
            exists) return 1 ;;
            esac
        fi
        ;;
    container)
        case $1 in
        exists) [[ -f $fixture_root/mock-containers/$2 ]] ;;
        clone)
            [[ ${2:-} == --help ]] && return 0
            "$mock_create_fail" && return 42
            mock_network=pasta
            cp "$fixture_root/mock-containers/$2" "$fixture_root/mock-containers/$3"
            printf '%s\n' "$4" >"$fixture_root/image"
            ;;
        esac
        ;;
    inspect)
        if [[ ${1:-} == --format ]]; then
            printf '%s\n' "$mock_network"
        else cat "$fixture_root/inspect.json"; fi
        ;;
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
            case ${cli_args[i]} in /setup/admin-key) cli_args[i]=$setup/admin-key ;; /setup/browser-password) cli_args[i]=$setup/browser-password ;; esac
        done
        "$scratch/fixture-cli" "${cli_args[@]}" --state "$mock_state"
        ;;
    create)
        "$mock_create_fail" && return 42
        [[ " $* " == *' --network host '* ]] || return 94
        printf '%s\n' "$@" >"$fixture_root/create-args"
        mock_network=host
        local mounts='[]' value source destination mode
        local -a args=("$@")
        for ((i = 0; i < ${#args[@]}; i++)); do
            if [[ ${args[i]} == -v ]]; then
                value=${args[i + 1]}
                IFS=: read -r source destination mode <<<"$value"
                mounts=$(jq -nc --argjson mounts "$mounts" --arg source "$source" --arg dest "$destination" --arg mode "$mode" '$mounts + [{Type:(if $source|startswith("/") then "bind" else "volume" end),Name:$source,Source:$source,Destination:$dest,Mode:$mode}]')
            fi
        done
        jq -n --argjson mounts "$mounts" '[{Image:"sha256:fixture-current",HostConfig:{NetworkMode:"host"},Config:{Cmd:["run"]},State:{Running:true},Mounts:$mounts}]' >"$fixture_root/inspect.json"
        touch "$fixture_root/mock-containers/lemongate"
        ;;
    cp)
        local source=${1#*:}
        source=${source#/state/}
        if [[ $2 == - ]]; then tar -C "$mock_state" -cpf - "$source"; else cp "$mock_state/$source" "$2"; fi
        ;;
    exec)
        if "$mock_export_failure"; then
            printf 'fixture: CA export unavailable\n' >&2
            return 1
        fi
        printf 'fixture-public-ca\n'
        ;;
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
    grep -q 'as lemongate systemctl --user enable --now lemongate.service' "$events"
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
    jq -n '[{Image:"sha256:fixture-previous",HostConfig:{NetworkMode:"host"},Config:{Cmd:["run"]},State:{Running:true},Mounts:[{Destination:"/state",Type:"volume",Name:"custom-state"},{Destination:"/secrets",Type:"bind",Source:"/fixture/secrets",Mode:"Z",Options:["rbind"],RW:false}]}]' >"$fixture_root/inspect.json"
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
    [[ $(awk '/^--network$/ {getline; print}' "$fixture_root/create-args") == host ]]
    grep -qx 'custom-state:/state' "$fixture_root/create-args"
    grep -qx '/fixture/secrets:/secrets:Z,rbind,ro' "$fixture_root/create-args"
    if grep -q 'container clone' "$events"; then exit 1; fi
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
    printf 'PASS missing native package fails before host changes\n'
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
    printf 'PASS prompts validate secrets before host changes\n'
)

case_missing_unit() (
    fixture
    mock_unit=false
    if (preflight) >"$work/output" 2>&1; then exit 1; fi
    grep -q 'unit is missing' "$work/output"
    if grep -q '^sudo ' "$events"; then exit 1; fi
    printf 'PASS missing native unit fails before host changes\n'
)

case_replacement_failure() (
    fixture
    method=podman
    stage_release
    backup_installation
    initialise_state
    read_origins
    jq -n '[{Image:"sha256:fixture-previous",HostConfig:{NetworkMode:"host"},Config:{Cmd:["run"]},State:{Running:true},Mounts:[{Destination:"/state",Type:"volume",Name:"custom-state"}]}]' >"$fixture_root/inspect.json"
    existing=true mock_create_fail=true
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
    printf 'PASS replacement creation failure restores the original container\n'
)

case_account_runtime() (
    fixture
    unset XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS
    prepare_account
    grep -q 'linger enable-linger lemongate' "$events"
    grep -q 'service start user@1001.service' "$events"
    grep -q 'as lemongate systemctl --user show-environment' "$events"
    printf 'PASS service-account manager starts without a caller session environment\n'
)

case_unavailable_user_manager() (
    fixture
    mock_manager_running=false
    if (prepare_account) >"$work/output" 2>&1; then exit 1; fi
    grep -q 'fixture: user manager unavailable' "$work/output"
    grep -q 'lemongate user manager could not be reached' "$work/output"
    printf 'PASS service-account manager errors remain visible\n'
)

case_account_command_boundary() (
    fixture
    # Exercise the production wrapper, rather than the account fixture.
    source "$root/install.sh"
    runuser() { printf '%s\n' "$@" >"$work/account-args"; }
    unset XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS
    as_account lemongate "$gateway_home" podman info
    grep -qx lemongate "$work/account-args"
    grep -qx 'env' "$work/account-args"
    grep -qx -- '-i' "$work/account-args"
    grep -qx 'XDG_RUNTIME_DIR=/run/user/1001' "$work/account-args"
    grep -qx 'DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1001/bus' "$work/account-args"
    grep -qx "HOME=$gateway_home" "$work/account-args"
    printf 'PASS gateway commands drop identity with explicit account environment\n'
)

case_new_account() (
    fixture
    mock_account_exists=false
    gateway_home=$fixture_root/new-service-home
    prepare_account
    grep -q "sudo useradd --user-group --create-home --home-dir $gateway_home --shell /usr/sbin/nologin lemongate" "$events"
    printf 'PASS fresh setup creates a dedicated non-login account\n'
)

case_subid_allocation() (
    fixture
    printf 'other:100000:65536\n' >"$work/subuid"
    printf 'another:300000:100000\n' >"$work/subgid"
    [[ $(available_subid_range "$work/subuid" "$work/subgid") == 400000-465535 ]]
    printf 'PASS subordinate ID allocation avoids both existing maps\n'
)

legacy_fixture() {
    legacy_user=previous legacy_home=$fixture_root/previous
    legacy_base=$legacy_home/.local/share/lemongate
    legacy_unit=$legacy_home/.config/systemd/user/lemongate.service
    legacy_state=$fixture_root/legacy-state
    mkdir -p "$legacy_state/credentials" "$(dirname "$legacy_unit")"
    printf '# Managed by LemonGate install.sh\n' >"$legacy_unit"
    printf 'fixture-private-ca\n' >"$legacy_state/ca-key"
    printf 'admin-key-fixture-12345' >"$legacy_state/credentials/admin-fixture"
    jq -n '{origin:"https://fixture:9443",admin_key_file:"/state/credentials/admin-fixture",password_hash:"fixture-hash",tls:"internal"}' >"$legacy_state/config.json"
    cp "$legacy_state/config.json" "$fixture_root/original-legacy-config"
    jq -n '[{HostConfig:{NetworkMode:"host",RestartPolicy:{Name:"unless-stopped"}},Config:{Cmd:["run"]},State:{Running:true},Mounts:[{Destination:"/state",Type:"volume",Name:"old-state"}]}]' >"$fixture_root/legacy-inspect.json"
    legacy_podman() {
        printf 'legacy podman %s\n' "$*" >>"$events"
        case $1 in
        inspect) cat "$fixture_root/legacy-inspect.json" ;;
        cp) tar -C "$legacy_state" -cpf - config.json ;;
        volume) tar -C "$legacy_state" -cpf - . ;;
        stop | start | update | rename) : ;;
        container) [[ $2 == exists && $3 == lemongate ]] ;;
        *) return 93 ;;
        esac
    }
    legacy_systemctl() { printf 'legacy service %s\n' "$*" >>"$events"; }
}

case_account_migration() (
    fixture
    method=podman existing=true migrating=true
    legacy_fixture
    stage_release
    backup_installation
    import_legacy
    read_origins
    start_gateway
    finish_install
    cmp "$fixture_root/original-legacy-config" "$legacy_state/config.json"
    cmp "$legacy_state/ca-key" "$mock_state/ca-key"
    cmp "$legacy_state/credentials/admin-fixture" "$mock_state/credentials/admin-fixture"
    [[ $(cat "$config_home/migrated-from") == previous && ! -e $config_home/install-pending ]]
    grep -q 'legacy service disable --now lemongate.service' "$events"
    grep -q 'legacy podman update --restart=no lemongate' "$events"
    printf 'PASS Podman account migration retains identity and original state\n'
)

case_migration_failure() (
    fixture
    method=podman existing=true migrating=true
    legacy_fixture
    stage_release
    backup_installation
    set +e
    (
        trap on_exit EXIT
        import_legacy
        exit 42
    ) >"$work/failure" 2>&1
    code=$?
    set -e
    [[ $code == 42 && -f $config_home/install-pending ]]
    cmp "$fixture_root/original-legacy-config" "$legacy_state/config.json"
    grep -q 'legacy service start lemongate.service' "$events"
    grep -q 'legacy podman update --restart=unless-stopped' "$events"
    printf 'PASS failed account migration resumes unchanged original\n'
)

case_custom_migration_refused() (
    fixture
    method=podman existing=true migrating=true
    legacy_fixture
    jq '.[0].Mounts += [{Destination:"/secrets",Type:"bind",Source:"/private"}]' "$fixture_root/legacy-inspect.json" >"$work/inspect"
    mv "$work/inspect" "$fixture_root/legacy-inspect.json"
    if (backup_installation) >"$work/output" 2>&1; then exit 1; fi
    grep -q 'Automatic account migration requires' "$work/output"
    if grep -q 'legacy service disable\|legacy podman stop' "$events"; then exit 1; fi
    printf 'PASS custom migration refuses before stopping the original\n'
)

case_binary_account_migration() (
    fixture
    method=binary existing=true migrating=true
    legacy_fixture
    mkdir -p "$legacy_base/state"
    cp -a "$legacy_state/." "$legacy_base/state/"
    jq --arg prefix "$legacy_base/state/credentials/" '.admin_key_file=($prefix+"admin-fixture")' "$legacy_state/config.json" >"$legacy_base/state/config.json"
    cp "$legacy_base/state/config.json" "$fixture_root/original-binary-config"
    stage_release
    backup_installation
    import_legacy
    read_origins
    start_gateway
    finish_install
    cmp "$fixture_root/original-binary-config" "$legacy_base/state/config.json"
    cmp "$legacy_state/ca-key" "$base/state/ca-key"
    jq -e --arg key "$base/state/credentials/admin-fixture" '.admin_key_file==$key and .password_hash=="fixture-hash"' "$base/state/config.json" >/dev/null
    [[ $(cat "$config_home/install-method") == binary ]]
    printf 'PASS binary account migration retains CA and relocates managed credential path\n'
)

case_migration_discovery() (
    fixture
    legacy_fixture
    legacy_config=$legacy_home/.config/lemongate
    mkdir -p "$legacy_config"
    printf 'binary\n' >"$legacy_config/install-method"
    mock_podman=false
    discover_legacy
    [[ $migrating == true && $existing == true && $method == binary ]]
    printf '%s\n' "$legacy_user" >"$config_home/migrated-from"
    migrating=false
    discover_legacy
    [[ $migrating == false ]]
    printf 'PASS previous-owner discovery and repeat-upgrade migration marker\n'
)

case_readiness_diagnostics() (
    fixture
    method=podman
    stage_release
    backup_installation
    initialise_state
    read_origins
    mock_ready=false
    if (start_gateway) >"$work/failed-ping" 2>&1; then exit 1; fi
    grep -q 'fixture: HTTPS connection refused' "$work/failed-ping"
    mock_export_failure=true
    if (start_gateway) >"$work/failed-export" 2>&1; then exit 1; fi
    grep -q 'fixture: CA export unavailable' "$work/failed-export"
    printf 'PASS readiness failure exposes HTTPS and CA-export errors\n'
)

case_wrong_network_refused() (
    fixture
    method=podman
    stage_release
    backup_installation
    initialise_state
    read_origins
    mock_network=pasta
    if (start_gateway) >"$work/wrong-network" 2>&1; then exit 1; fi
    grep -q 'must use host networking' "$work/wrong-network"
    if grep -q 'enable --now lemongate.service' "$events"; then exit 1; fi
    printf 'PASS isolated container networking is rejected before service startup\n'
)

case_default_mount_options() (
    fixture
    jq -n '[{HostConfig:{NetworkMode:"host"},Config:{Cmd:["run"]},Mounts:[{Type:"volume",Name:"lemongate-state",Destination:"/state",Options:["nodev","nosuid","noexec","rbind"],RW:true}]}]' >"$fixture_root/inspect.json"
    prepare_container_replacement
    printf '%s\n' "${create_args[@]}" >"$work/args"
    grep -qx 'lemongate-state:/state:nodev,noexec,nosuid,rbind' "$work/args"
    printf 'PASS standard volume security options survive replacement\n'
)

case_fresh_install() (
    fixture
    legacy_fixture
    fresh=true
    backup_root=$fixture_root/private/backups
    config_home=$fixture_root/etc/lemongate
    mkdir -p "$backup_root" "$config_home" "$legacy_home/.config/lemongate"
    printf 'partial-config\n' >"$config_home/install-pending"
    printf 'old-personal-method\n' >"$legacy_home/.config/lemongate/install-method"
    printf 'old-service-state\n' >"$gateway_home/old-state"
    printf '{"native":"keep"}\n' >"$native_config"
    archive_for_fresh_install
    [[ -f $fresh_backup/service-home/old-state && ! -e $gateway_home/old-state ]]
    [[ -f $fresh_backup/installer-config/install-pending && ! -e $config_home/install-pending ]]
    [[ -f $fresh_backup/personal-installer-config/install-method && ! -e $legacy_home/.config/lemongate/install-method ]]
    [[ -f $fresh_backup/personal.service && ! -e $legacy_unit ]]
    [[ $existing == false && $migrating == false && -z $method ]]
    grep -q 'legacy podman rename lemongate lemongate-retired-' "$events"
    grep -q 'sudo systemctl stop user@1001.service' "$events"
    jq -e '.native=="keep"' "$native_config" >/dev/null
    printf 'PASS fresh setup retires personal service and archives partial state without touching native Lemonade\n'
)

case_fresh_discovery() (
    fixture
    fresh=true mock_account_exists=false
    discover_installed_gateway() { fail 'Fresh setup entered upgrade discovery.'; }
    preflight
    [[ $existing == false && $migrating == false && -z $method ]]
    if grep -q '^sudo ' "$events"; then exit 1; fi
    printf 'PASS explicit fresh setup bypasses previous installation discovery before host changes\n'
)

case_binary
case_podman
case_selection
case_missing_native
case_checksum
case_native_rollback
case_prompts
case_missing_unit
case_replacement_failure
case_account_runtime
case_unavailable_user_manager
case_account_command_boundary
case_new_account
case_subid_allocation
case_account_migration
case_migration_failure
case_custom_migration_refused
case_binary_account_migration
case_migration_discovery
case_readiness_diagnostics
case_wrong_network_refused
case_default_mount_options
case_fresh_install
case_fresh_discovery

#!/usr/bin/env bash
# Run with sudo bash (or as root). All prompts use the terminal, including curl | bash.
set -euo pipefail

REPOSITORY=0x04-GuiltySpark/lemongate
IMAGE_NAME=ghcr.io/0x04-guiltyspark/lemongate
NATIVE_GUIDE=https://lemonade-server.ai/docs/guide/install/linux/

fail() {
    printf 'LemonGate: %s\n' "$*" >&2
    exit 1
}
message() { printf '\n%s\n' "$*"; }

# ---- Read-only discovery and prompts (before host changes) ----
# Root coordinates host setup; every gateway command drops to the service account.
as_account() {
    local account=$1 account_home=$2
    shift 2
    local account_uid
    account_uid=$(id -u "$account")
    # shellcheck disable=SC2016 # Expand HOME and argv only after dropping identity.
    runuser -u "$account" -- env -i HOME="$account_home" USER="$account" LOGNAME="$account" \
        PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C \
        XDG_RUNTIME_DIR="/run/user/$account_uid" DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$account_uid/bus" \
        sh -c 'cd "$HOME" && exec "$@"' sh "$@" 3>&- 9>&-
}
gateway_podman() { as_account lemongate "$gateway_home" podman "$@"; }
gateway_systemctl() { as_account lemongate "$gateway_home" systemctl --user "$@"; }
legacy_podman() { as_account "$legacy_user" "$legacy_home" podman "$@"; }
legacy_systemctl() { as_account "$legacy_user" "$legacy_home" systemctl --user "$@"; }
# Explicit privilege boundary, also used by the isolated installer fixtures.
root_do() { "$@"; }

preflight() {
    [[ $(uname -s) == Linux ]] || fail 'This installer requires native Linux with systemd.'
    [[ $(id -u) == 0 ]] || fail 'Run this installer with sudo bash, or as root. Gateway processes still run rootless as lemongate.'
    for tool in curl systemctl loginctl runuser getent useradd usermod tar sha256sum mktemp flock awk hostname grep install tr ps; do
        command -v "$tool" >/dev/null || fail "Required command missing: $tool"
    done
    native_package=false
    if command -v rpm >/dev/null && rpm -q lemonade-server >/dev/null 2>&1; then native_package=true; fi
    if command -v dpkg-query >/dev/null && [[ $(dpkg-query -W -f='${Status}' lemonade-server 2>/dev/null || true) == 'install ok installed' ]]; then native_package=true; fi
    if command -v pacman >/dev/null && pacman -Q lemonade-server >/dev/null 2>&1; then native_package=true; fi
    "$native_package" || fail "Install native lemonade-server first: $NATIVE_GUIDE (use the distro package, not Snap). Then rerun this installer."
    [[ $(systemctl show lemond.service -p LoadState --value) == loaded ]] || fail "The native lemond.service unit is missing. Follow $NATIVE_GUIDE; do not use Snap."
    [[ $(systemctl show lemond.service -p User --value) == lemonade && $(systemctl show lemond.service -p StateDirectory --value) == lemonade ]] || fail 'This service uses a custom user/state directory. Use docs/linux-server.md to configure that installation manually.'
    local command_line
    command_line=$(systemctl show lemond.service -p ExecStart --value)
    [[ $command_line != *--config-dir* && $command_line != *--host* && $command_line != *--port* ]] || fail 'Remove conflicting directory/host/port ExecStart overrides or use the manual guide; these override config.json.'
    gateway_home=/var/lib/lemongate
    if getent passwd lemongate >/dev/null; then
        [[ $(getent passwd lemongate | cut -d: -f6) == "$gateway_home" && $(id -u lemongate) != 0 ]] || fail 'Existing lemongate account has an unexpected home or UID. Resolve this before installing.'
    fi
    base=$gateway_home/.local/share/lemongate
    config_home=/etc/lemongate
    backup_root=/var/lib/private/lemongate-installer/backups
    release_root=/opt/lemongate/releases
    bundle_link=/opt/lemongate/current
    unit_file=$gateway_home/.config/systemd/user/lemongate.service
    native_config=/var/lib/lemonade/config.json
    native_keys=/etc/lemond.keys.env
    native_dropin=/etc/systemd/system/lemond.service.d/90-lemongate.conf
    method='' existing=false migrating=false
    if ! "$fresh"; then discover_installed_gateway; fi
    case $(uname -m) in x86_64) arch=amd64 ;; aarch64 | arm64) arch=arm64 ;; *) fail 'Only Linux amd64 and arm64 bundles are available.' ;; esac
    if command -v dnf >/dev/null; then
        package_manager=dnf
    elif command -v apt-get >/dev/null; then
        package_manager=apt
    elif command -v pacman >/dev/null; then
        package_manager=pacman
    elif command -v zypper >/dev/null; then
        package_manager=zypper
    else package_manager=none; fi
}

discover_installed_gateway() {
    [[ ! -e $config_home/install-pending ]] || fail "A previous first-time setup did not complete. Recovery backup is recorded in $config_home/install-pending. Follow docs/linux-server.md to finish native configuration, then remove that marker and rerun."
    method='' existing=false
    if [[ -f $config_home/install-method ]]; then
        IFS= read -r method <"$config_home/install-method"
        [[ $method == podman || $method == binary ]] || fail 'Invalid saved installation method; inspect your private installer metadata.'
        existing=true
    fi
    if command -v podman >/dev/null; then
        # A stopped account manager is bootstrapped after confirmation. Metadata
        # still identifies existing installs when its runtime directory is absent.
        if getent passwd lemongate >/dev/null && [[ -d /run/user/$(id -u lemongate) ]]; then
            if gateway_podman container exists lemongate; then
                [[ $method != binary ]] || fail 'Both binary and Podman installations exist. Resolve the duplicate before upgrading.'
                method=podman existing=true
            else
                local code=$?
                [[ $code == 1 ]] || fail 'Podman could not inspect containers; fix rootless Podman before retrying.'
            fi
        fi
    elif [[ $method == podman ]]; then
        fail 'This is a Podman installation but Podman is missing. Restore Podman; upgrades never switch methods.'
    fi
    [[ ! -L $unit_file ]] || fail 'The user service is a symlink; preserve its custom setup using the manual guide.'
    if [[ -e $unit_file ]]; then
        grep -q '^# Managed by LemonGate install.sh$' "$unit_file" || fail 'An unmanaged lemongate.service already exists. Preserve its paths/options and use the manual upgrade guide.'
        if [[ -z $method ]]; then fail 'A service exists without installer metadata; resolve the incomplete installation before continuing.'; fi
    fi
    if [[ $method == binary ]]; then
        [[ -x $bundle_link/bin/lemongate && -f $base/state/config.json ]] || fail 'The binary installation is incomplete; restore its current bundle/state from backup.'
    fi
    if [[ -z $method && -e $base/state/config.json ]]; then fail 'Existing binary state found without metadata; use the manual guide to recover it.'; fi
    discover_legacy
}

prompt_secret() {
    local label=$1 result
    while true; do
        printf '%s: ' "$label" >&3
        IFS= read -rs -u 3 result || fail 'Input ended; nothing was installed.'
        printf '\n' >&3
        if [[ ${#result} -ge 16 && ${#result} -le 72 && $result != *[[:cntrl:]]* && $result != [[:space:]]* && $result != *[[:space:]] ]]; then
            printf -v "$2" '%s' "$result"
            return
        fi
        printf 'Use 16–72 bytes, with no control characters or leading/trailing whitespace.\n' >&3
    done
}

discover_legacy() {
    migrating=false
    [[ -n ${legacy_user:-} ]] || return 0
    [[ $legacy_user =~ ^[a-zA-Z_][a-zA-Z0-9_.-]*\$?$ ]] || fail 'Invalid previous installation owner.'
    # Completed migrations must not depend on the retired account's runtime.
    if [[ -f $config_home/migrated-from ]] && [[ $(cat "$config_home/migrated-from") == "$legacy_user" ]]; then return 0; fi
    local entry legacy_method=''
    entry=$(getent passwd "$legacy_user") || fail 'Previous installation owner does not exist.'
    legacy_home=$(cut -d: -f6 <<<"$entry")
    [[ $legacy_home == /* && $(id -u "$legacy_user") != 0 ]] || fail 'Invalid previous installation account.'
    legacy_base=$legacy_home/.local/share/lemongate
    legacy_config=$legacy_home/.config/lemongate
    legacy_unit=$legacy_home/.config/systemd/user/lemongate.service
    if [[ -f $legacy_config/install-method ]]; then
        IFS= read -r legacy_method <"$legacy_config/install-method"
        [[ $legacy_method == podman || $legacy_method == binary ]] || fail 'Invalid previous installation metadata.'
    fi
    if command -v podman >/dev/null; then
        if legacy_podman container exists lemongate; then
            [[ $legacy_method != binary ]] || fail 'Previous owner has both installation methods.'
            legacy_method=podman
        else
            local code=$?
            [[ $code == 1 ]] || fail 'Cannot inspect rootless Podman for the previous owner. Restore its user runtime before migrating.'
        fi
    fi
    [[ -n $legacy_method ]] || return 0
    "$existing" && fail 'Both service-account and previous-user installations exist. Resolve the duplicate before continuing.'
    [[ ! -e $legacy_config/install-pending ]] || fail 'Finish or recover the previous installation before migrating.'
    if [[ -e $legacy_unit ]]; then
        if [[ -L $legacy_unit ]] || ! grep -q '^# Managed by LemonGate install.sh$' "$legacy_unit"; then fail 'Previous service is customised; migrate using docs/upgrades.md.'; fi
    fi
    method=$legacy_method existing=true migrating=true
}

# ---- Dedicated account and rootless runtime ----
archive_for_fresh_install() {
    fresh_backup=$(mktemp -d "$backup_root/fresh-$(date -u +%Y%m%dT%H%M%SZ)-XXXXXXXX")
    printf 'Previous gateway archives: %s\n' "$fresh_backup"
    local account_uid retired
    if [[ -n $legacy_user ]]; then
        [[ $legacy_user =~ ^[a-zA-Z_][a-zA-Z0-9_.-]*\$?$ ]] || fail 'Invalid previous installation owner.'
        legacy_home=$(getent passwd "$legacy_user" | cut -d: -f6)
        [[ $legacy_home == /* && $(id -u "$legacy_user") != 0 ]] || fail 'Invalid previous installation account.'
        legacy_unit=$legacy_home/.config/systemd/user/lemongate.service
        if [[ -e $legacy_unit ]]; then
            if [[ -L $legacy_unit ]] || ! grep -q '^# Managed by LemonGate install.sh$' "$legacy_unit"; then fail 'Custom personal-account service; stop it manually before a fresh installation.'; fi
            legacy_systemctl disable --now lemongate.service
            root_do mv -- "$legacy_unit" "$fresh_backup/personal.service"
            legacy_systemctl daemon-reload
        fi
        if command -v podman >/dev/null && [[ -d $legacy_home/.local/share/containers || -e $fresh_backup/personal.service ]]; then
            if legacy_podman container exists lemongate; then
                legacy_podman inspect lemongate >"$fresh_backup/personal-container.json"
                retired="lemongate-retired-$(date -u +%Y%m%dT%H%M%SZ)-$$"
                legacy_podman stop --ignore lemongate >/dev/null
                legacy_podman update --restart=no lemongate >/dev/null
                legacy_podman rename lemongate "$retired"
                printf '%s\n' "$retired" >"$fresh_backup/personal-container-name"
            else
                local code=$?
                [[ $code == 1 ]] || fail 'Cannot inspect the previous gateway; restore its user runtime before retrying.'
            fi
        fi
        if [[ -d $legacy_home/.config/lemongate ]]; then root_do mv -- "$legacy_home/.config/lemongate" "$fresh_backup/personal-installer-config"; fi
    fi
    if getent passwd lemongate >/dev/null; then
        account_uid=$(id -u lemongate)
        root_do loginctl disable-linger lemongate
        root_do systemctl stop "user@$account_uid.service"
        if loginctl show-user lemongate >/dev/null 2>&1; then root_do loginctl terminate-user lemongate; fi
        [[ -z $(ps -u "$account_uid" -o pid=) ]] || fail 'The lemongate account still has running processes; stop them before archiving its home.'
        if [[ -e $gateway_home ]]; then root_do mv -- "$gateway_home" "$fresh_backup/service-home"; fi
        root_do install -d -m 700 -o lemongate -g lemongate "$gateway_home"
    fi
    if [[ -e $config_home ]]; then root_do mv -- "$config_home" "$fresh_backup/installer-config"; fi
    method='' existing=false migrating=false
}

prepare_account() {
    if ! getent passwd lemongate >/dev/null; then
        [[ ! -e $gateway_home ]] || fail 'Unowned /var/lib/lemongate already exists; inspect it before creating the account.'
        root_do useradd --user-group --create-home --home-dir "$gateway_home" --shell /usr/sbin/nologin lemongate
    fi
    root_do chmod 700 "$gateway_home"
    root_do loginctl enable-linger lemongate
    root_do systemctl start "user@$(id -u lemongate).service"
    gateway_systemctl show-environment >/dev/null || fail 'The lemongate user manager could not be reached; inspect its user@ service.'
}

available_subid_range() {
    local start end
    start=$(awk -F: 'BEGIN {next_id=100000} NF==3 && $2+$3>next_id {next_id=$2+$3} END {printf "%.0f\n", next_id}' "$@")
    end=$((start + 65535))
    ((end < 4294967295)) || fail 'No subordinate ID range is available.'
    printf '%s-%s\n' "$start" "$end"
}

prepare_subids() {
    local file range account_uid
    account_uid=$(id -u lemongate)
    # Pick one unused range across both maps; never assume 100000 is free.
    for file in /etc/subuid /etc/subgid; do [[ -e $file ]] || root_do install -m 644 /dev/null "$file"; done
    range=$(available_subid_range /etc/subuid /etc/subgid)
    for file in subuid subgid; do
        if ! awk -F: -v uid="$account_uid" '$1=="lemongate" || $1==uid {if ($3>=65536) found=1} END {exit !found}' "/etc/$file"; then
            if [[ $file == subuid ]]; then
                root_do usermod --add-subuids "$range" lemongate
            else root_do usermod --add-subgids "$range" lemongate; fi
        fi
    done
    if ! command -v newuidmap >/dev/null || ! command -v newgidmap >/dev/null; then fail 'Install newuidmap/newgidmap (uidmap on Debian/Ubuntu, shadow-utils on Fedora, shadow on Arch/SUSE), then retry.'; fi
}

backup_legacy() {
    legacy_enabled=false legacy_running=false
    if [[ -e $legacy_unit ]]; then
        cp -p "$legacy_unit" "$backup/legacy.service"
        if legacy_systemctl is-enabled --quiet lemongate.service; then legacy_enabled=true; fi
        if legacy_systemctl is-active --quiet lemongate.service; then legacy_running=true; fi
    fi
    if [[ $method == podman ]]; then
        legacy_podman inspect lemongate >"$backup/legacy-container.json"
        jq -e '.[0] | .HostConfig.NetworkMode == "host" and .Config.Cmd == ["run"] and (.Mounts | length == 1 and .[0].Destination == "/state" and .[0].Type == "volume")' "$backup/legacy-container.json" >/dev/null || fail 'Automatic account migration requires just one named /state volume. Preserve custom mounts with docs/upgrades.md.'
        legacy_podman cp lemongate:/state/config.json - | tar -xO >"$work/gateway-config.json"
        jq -e '.tls == "internal" and (.admin_key_file | test("^/state/credentials/admin-[A-Za-z0-9]+$")) and ((.password_file // "") == "") and .federation == null' "$work/gateway-config.json" >/dev/null || fail 'Migrate external secrets/custom TLS/provider configuration manually before changing accounts.'
        legacy_running=$(jq -r '.[0].State.Running' "$backup/legacy-container.json")
        legacy_restart=$(jq -r '.[0].HostConfig.RestartPolicy.Name // "no"' "$backup/legacy-container.json")
        legacy_stopped=true
        if [[ -e $legacy_unit ]]; then legacy_systemctl disable --now lemongate.service; fi
        legacy_podman stop --ignore lemongate >/dev/null
        legacy_podman volume export "$(jq -r '.[0].Mounts[0].Name' "$backup/legacy-container.json")" >"$backup/state.tar"
    else
        [[ -e $legacy_unit && -f $legacy_base/state/config.json ]] || fail 'Previous binary installation is incomplete.'
        jq -e --arg path "$legacy_base/state/credentials/" '.tls == "internal" and (.admin_key_file | startswith($path)) and (.admin_key_file | split("/")[-1] | test("^admin-[A-Za-z0-9]+$")) and ((.password_file // "") == "") and .federation == null' "$legacy_base/state/config.json" >/dev/null || fail 'Migrate external secrets/custom configuration manually before changing accounts.'
        legacy_stopped=true
        legacy_systemctl disable --now lemongate.service
        as_account "$legacy_user" "$legacy_home" flock -n "$legacy_base/state/.run.lock" tar -C "$legacy_base/state" -cpf - . >"$backup/state.tar"
    fi
    tar -tf "$backup/state.tar" >/dev/null
    printf '%s\n' "$legacy_user" >"$backup/previous-owner"
}

import_legacy() {
    printf '%s\n' "$backup" >"$config_home/install-pending"
    if [[ $method == podman ]]; then
        # Never import into an existing volume or overwrite a partial migration.
        if gateway_podman volume exists lemongate-state; then fail 'Target volume already exists; inspect the previous migration before retrying.'; fi
        gateway_podman volume create lemongate-state >/dev/null
        gateway_podman volume import lemongate-state - <"$backup/state.tar"
        gateway_podman create --name lemongate --network host -v lemongate-state:/state "$image" run >/dev/null
    else
        [[ ! -e $base/state ]] || fail 'Target binary state already exists; inspect it before retrying.'
        as_account lemongate "$gateway_home" mkdir -m 700 "$base/state"
        as_account lemongate "$gateway_home" tar -C "$base/state" --no-same-owner -xpf - <"$backup/state.tar"
        jq --arg prefix "$base/state/credentials/" '.admin_key_file=($prefix + (.admin_key_file | split("/")[-1]))' "$base/state/config.json" >"$work/migrated-config.json"
        # shellcheck disable=SC2016 # Positional parameter belongs to the child shell.
        as_account lemongate "$gateway_home" sh -c 'umask 077; cat > "$1"' sh "$base/state/config.json" <"$work/migrated-config.json"
    fi
    printf '%s\n' "$method" >"$config_home/install-method"
    # Only the destination copy is touched; the original state remains intact.
}

restore_legacy() {
    if [[ $method == podman ]]; then legacy_podman update --restart="${legacy_restart:-no}" lemongate >/dev/null || true; fi
    if "$legacy_enabled"; then legacy_systemctl enable lemongate.service || true; fi
    if "$legacy_running"; then
        if [[ -e $legacy_unit ]]; then
            legacy_systemctl start lemongate.service || true
        elif [[ $method == podman ]]; then legacy_podman start lemongate >/dev/null || true; fi
    fi
    printf 'Previous installation retained; resolve the failed destination from its private backup before retrying.\n' >&2
}

collect_settings() {
    if "$fresh"; then message 'Fresh install: retire previous gateways and archive their state. Choose credentials again; laptop CA trust must be updated.'; fi
    if "$migrating"; then message "Migrate the $legacy_user $method installation to lemongate, preserving state and CA. Keep the old copy stopped for recovery."; fi
    if "$existing"; then
        message "Detected $method installation. Upgrade/reinstall the latest release; retain credentials, state and CA."
    else
        api_key='' admin_key='' browser_password='' confirmation=''
        server_name=$(hostname -s)
        printf 'Server hostname [%s]: ' "$server_name" >&3
        IFS= read -r -u 3 answer
        server_name=${answer:-$server_name}
        [[ $server_name =~ ^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$ ]] || fail 'Use the short hostname (letters, digits and hyphens), without a domain.'
        printf 'HTTPS port [8443]: ' >&3
        IFS= read -r -u 3 answer
        port=${answer:-8443}
        if ! [[ $port =~ ^[0-9]{4,5}$ ]] || ! ((10#$port >= 1024 && 10#$port <= 65535)); then fail 'Choose an unprivileged port from 1024 to 65535.'; fi
        port=$((10#$port))
        printf 'Use the same chosen keys for Lemonade and your password manager.\n' >&3
        while true; do
            prompt_secret 'LEMONADE_API_KEY (regular harness key)' api_key
            prompt_secret 'LEMONADE_ADMIN_API_KEY (different administrator key)' admin_key
            if [[ $api_key =~ ^[A-Za-z0-9._~+/=-]+$ && $admin_key =~ ^[A-Za-z0-9._~+/=-]+$ && $api_key != "$admin_key" ]]; then break; fi
            printf 'Keys must differ and use only letters, digits or . _ ~ + / = - (no spaces).\n' >&3
        done
        while true; do
            prompt_secret 'LemonGate browser password (separate from both API keys)' browser_password
            prompt_secret 'Confirm browser password' confirmation
            if [[ $browser_password == "$confirmation" && $browser_password != "$api_key" && $browser_password != "$admin_key" ]]; then break; fi
            printf 'Passwords must match and must differ from the API keys.\n' >&3
        done
        unset confirmation
        message 'Fresh install: prefer Podman; use the binary bundle if unavailable. Enable a user service at boot with lingering. Configure native Lemonade keys, loopback binding and allowed origins.'
    fi
    printf 'Continue? [y/N]: ' >&3
    IFS= read -r -u 3 answer
    [[ $answer == y || $answer == Y ]] || fail 'Cancelled; nothing was installed.'
}

# ---- Packages and verified release staging ----
install_packages() {
    case $package_manager in
    dnf) root_do dnf install -y "$@" ;;
    apt)
        root_do apt-get update
        root_do apt-get install -y "$@"
        ;;
    pacman) root_do pacman -S --needed --noconfirm "$@" ;;
    zypper) root_do zypper --non-interactive install "$@" ;;
    *) fail "Install these prerequisites with your distro package manager, then rerun: $*" ;;
    esac
}

choose_method() {
    command -v jq >/dev/null || install_packages jq
    if [[ -z $method ]]; then
        method=binary
        if [[ $arch == amd64 ]]; then
            if [[ $package_manager == apt ]] && ! command -v podman >/dev/null; then root_do apt-get update; fi
            if command -v podman >/dev/null; then
                method=podman
            else
                local available=false
                case $package_manager in
                dnf) if dnf -q list --available podman >/dev/null 2>&1; then available=true; fi ;;
                apt) if apt-cache show podman >/dev/null 2>&1; then available=true; fi ;;
                pacman) if pacman -Si podman >/dev/null 2>&1; then available=true; fi ;;
                zypper) if zypper --non-interactive info podman >/dev/null 2>&1; then available=true; fi ;;
                esac
                if "$available"; then
                    install_packages podman
                    method=podman
                fi
            fi
        fi
    fi
    if [[ $method == podman ]]; then
        if ! command -v newuidmap >/dev/null || ! command -v newgidmap >/dev/null; then
            case $package_manager in
            apt) install_packages uidmap ;;
            dnf) install_packages shadow-utils ;;
            pacman | zypper) install_packages shadow ;;
            *) fail 'Install newuidmap/newgidmap, then retry.' ;;
            esac
        fi
        [[ $arch == amd64 ]] || fail 'This Podman image supports amd64 only; do not change methods silently.'
        prepare_subids
        gateway_podman info >/dev/null || fail 'Rootless Podman is unavailable; fix its user namespace/runtime configuration, then rerun.'
    fi
    printf 'Installation method: %s\n' "$method"
}

download() {
    curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --tlsv1.2 \
        --connect-timeout 15 --max-time 300 --max-filesize 524288000 "$1" -o "$2"
}

stage_release() {
    download "https://api.github.com/repos/$REPOSITORY/releases/latest" "$work/release.json"
    version=$(jq -er '.tag_name | select(test("^v[0-9]+\\.[0-9]+\\.[0-9]+$"))' "$work/release.json")
    # File-based managed setup first ships in v0.4.0.
    local major minor remainder
    IFS=. read -r major minor remainder <<<"${version#v}"
    if ! [[ $remainder =~ ^[0-9]+$ ]] || ! ((10#$major > 0 || 10#$minor >= 4)); then fail 'The latest release does not yet contain the guided installer support (requires v0.4.0 or later).'; fi
    image="$IMAGE_NAME:$version"
    if [[ $method == podman ]]; then
        gateway_podman pull "$image"
        return
    fi
    local name="lemongate_${version#v}_linux_${arch}.tar.gz" checksum prefix entry
    download "https://github.com/$REPOSITORY/releases/download/$version/SHA256SUMS" "$work/SHA256SUMS"
    download "https://github.com/$REPOSITORY/releases/download/$version/$name" "$work/$name"
    checksum=$(awk -v file="$name" '$2 == file { print $1 }' "$work/SHA256SUMS")
    [[ $checksum =~ ^[a-f0-9]{64}$ ]] || fail 'Expected exactly one release checksum for the selected bundle.'
    (cd "$work" && printf '%s  %s\n' "$checksum" "$name" | sha256sum --check --status) || fail 'Bundle checksum mismatch; nothing was executed.'
    prefix="lemongate_${version#v}_linux_${arch}"
    tar -tzf "$work/$name" >"$work/archive-names"
    while IFS= read -r entry; do
        [[ $entry == "$prefix" || $entry == "$prefix/" || $entry == "$prefix/"* ]] || fail 'Unexpected archive root.'
        [[ /$entry/ != */../* && $entry != *\\* ]] || fail 'Unsafe archive path.'
    done <"$work/archive-names"
    # Reject links and special files, including any that could redirect extraction.
    tar -tvzf "$work/$name" | awk '{ total += $3; count++ } substr($0,1,1) != "-" && substr($0,1,1) != "d" { bad=1 } END { exit (bad || total > 536870912 || count > 10000) }' || fail 'Archive contains links/special files or exceeds extraction limits.'
    root_do install -d -m 755 "$release_root"
    stage=$(mktemp -d "$release_root/.stage.XXXXXXXX")
    tar -xzf "$work/$name" -C "$stage" --no-same-owner --no-same-permissions
    for entry in lemongate lemongate-adapter authcrunch; do
        [[ -f $stage/$prefix/bin/$entry && ! -L $stage/$prefix/bin/$entry ]] || fail "Bundle missing $entry"
        chmod 755 "$stage/$prefix/bin/$entry"
    done
    release_path="$release_root/${version}-$(basename "$stage")"
    mv "$stage/$prefix" "$release_path"
    rmdir "$stage"
    stage=
    chmod -R a+rX "$release_path"
}

# ---- Private backups, state setup and native service configuration ----
backup_installation() {
    backup=$(mktemp -d "$backup_root/$(date -u +%Y%m%dT%H%M%SZ)-XXXXXXXX")
    if [[ -f $unit_file ]]; then cp -p "$unit_file" "$backup/lemongate.service"; fi
    if "$migrating"; then
        backup_legacy
        return
    fi
    if "$existing"; then
        if [[ $method == podman ]]; then
            gateway_podman inspect lemongate >"$backup/container.json"
            jq -er '.[0].Image' "$backup/container.json" >"$backup/previous-image.txt"
            jq -e '.[0].HostConfig.NetworkMode == "host" and .[0].Config.Cmd == ["run"]' "$backup/container.json" >/dev/null || fail 'Custom container network/command; use the manual upgrade guide.'
            state_mount=$(jq -er '.[0].Mounts | map(select(.Destination == "/state")) | if length == 1 then .[0] else error("state mount missing/ambiguous") end' "$backup/container.json")
            gateway_podman cp lemongate:/state/config.json - | tar -xO >"$work/gateway-config.json"
            jq -e '.tls == "internal"' "$work/gateway-config.json" >/dev/null || fail 'Custom TLS deployment: use the manual guide to preserve its certificate workflow.'
            old_running=$(jq -r '.[0].State.Running' "$backup/container.json")
            if [[ -f $unit_file ]]; then gateway_systemctl stop lemongate.service; fi
            gateway_stopped=true
            gateway_podman stop --ignore lemongate >/dev/null
            if [[ $(jq -r .Type <<<"$state_mount") == volume ]]; then
                gateway_podman volume export "$(jq -er .Name <<<"$state_mount")" >"$backup/state.tar"
            elif [[ $(jq -r .Type <<<"$state_mount") == bind ]]; then
                as_account lemongate "$gateway_home" podman unshare tar -C "$(jq -er .Source <<<"$state_mount")" -cpf - . >"$backup/state.tar"
            else fail 'Unsupported state mount type; use the manual guide.'; fi
        else
            jq -e '.tls == "internal"' "$base/state/config.json" >/dev/null || fail 'Custom TLS deployment: use the manual upgrade guide.'
            readlink -f "$bundle_link" >"$backup/previous-bundle.txt"
            if gateway_systemctl is-active --quiet lemongate.service; then old_running=true; else old_running=false; fi
            gateway_stopped=true
            if [[ -f $unit_file ]]; then gateway_systemctl stop lemongate.service; fi
            as_account lemongate "$gateway_home" flock -n "$base/state/.run.lock" tar -C "$base/state" -cpf - . >"$backup/state.tar"
        fi
        tar -tf "$backup/state.tar" >/dev/null
    fi
}

initialise_state() {
    setup=$(as_account lemongate "$gateway_home" mktemp -d "$gateway_home/.setup.XXXXXXXX")
    # shellcheck disable=SC2016 # Positional parameter belongs to the child shell.
    printf '%s' "$admin_key" | as_account lemongate "$gateway_home" sh -c 'umask 077; cat > "$1"' sh "$setup/admin-key"
    # shellcheck disable=SC2016
    printf '%s' "$browser_password" | as_account lemongate "$gateway_home" sh -c 'umask 077; cat > "$1"' sh "$setup/browser-password"
    local -a args=(init --managed-secrets --origin "https://${server_name}:${port}"
        --alias "https://${server_name}.local:${port}" --alias "https://${server_name}.home.arpa:${port}")
    local interface='' address=''
    if command -v ip >/dev/null; then
        interface=$(ip -4 route show default | awk '{for(i=1;i<=NF;i++) if($i=="dev") {print $(i+1); exit}}' || true)
        if [[ -n $interface ]]; then
            address=$(ip -4 addr show dev "$interface" | awk '/inet / {sub(/\/.*/, "", $2); print $2; exit}' || true)
            if [[ $address =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then args+=(--alias "https://${address}:${port}"); fi
        fi
    fi
    if [[ $method == podman ]]; then
        gateway_podman volume create lemongate-state >/dev/null
        gateway_podman run --rm --network host --hostname "$server_name" \
            -v lemongate-state:/state -v "$setup:/setup:ro,Z" "$image" \
            "${args[@]}" --admin-key-file /setup/admin-key --password-file /setup/browser-password
        gateway_podman create --name lemongate --network host -v lemongate-state:/state "$image" run >/dev/null
    else
        as_account lemongate "$gateway_home" "$release_path/bin/lemongate" "${args[@]}" --state "$base/state" \
            --admin-key-file "$setup/admin-key" --password-file "$setup/browser-password"
        # Retain a usable bundle reference if native configuration needs recovery.
        ln -s "$release_path" "$work/current"
        mv -Tf "$work/current" "$bundle_link"
    fi
    rm -f "$setup/admin-key" "$setup/browser-password"
    rmdir "$setup"
    setup=
    unset browser_password
}

read_origins() {
    if [[ $method == podman ]]; then
        if "$existing"; then
            # Read saved origins without starting the stopped container.
            gateway_podman cp lemongate:/state/config.json - | tar -xO >"$work/gateway-config.json"
            origins=$(jq -er '[.origin] + (.aliases // []) | join(",")' "$work/gateway-config.json")
        else
            origins=$(gateway_podman run --rm --network host -v lemongate-state:/state "$image" origins)
        fi
    else
        origins=$(as_account lemongate "$gateway_home" "$release_path/bin/lemongate" origins --state "$base/state")
    fi
    [[ -n $origins && $origins != *$'\n'* ]] || fail 'No valid saved HTTPS origins.'
}

root_write() {
    local source=$1 target=$2 owner=$3 group=$4 mode=$5 temp
    [[ ! -L $target ]] || fail "Refusing to replace symlink: $target"
    temp=$(root_do mktemp "${target}.lemongate.XXXXXXXX")
    root_do install -m "$mode" -o "$owner" -g "$group" "$source" "$temp"
    root_do mv -f -- "$temp" "$target"
}

configure_native() {
    local path name
    root_do systemctl is-active --quiet lemond.service && native_was_running=true || native_was_running=false
    root_do systemctl is-enabled --quiet lemond.service && native_was_enabled=true || native_was_enabled=false
    native_changed=true
    root_do systemctl stop lemond.service
    for name in config keys dropin; do
        case $name in config) path=$native_config ;; keys) path=$native_keys ;; dropin) path=$native_dropin ;; esac
        root_do test ! -L "$path" || fail "Refusing native configuration symlink: $path"
        if root_do test -e "$path"; then
            root_do test -f "$path" || fail "Native configuration is not a regular file: $path"
            root_do cp -p -- "$path" "$backup/native-$name"
        else touch "$backup/no-native-$name"; fi
    done
    if root_do test -e "$native_config"; then root_do cat "$native_config" | jq . >"$work/native.json"; else printf '{}\n' >"$work/native.json"; fi
    jq -e 'type == "object" and ((.allowed_origins // "") | type == "string")' "$work/native.json" >/dev/null || fail 'Native config must be a JSON object with string allowed_origins.'
    jq --arg origins "$origins" '. + {host:"127.0.0.1",port:13305,allowed_origins:([((.allowed_origins // "") | split(",")[] | select(length > 0 and . != "*")),($origins | split(",")[])] | unique | join(","))}' "$work/native.json" >"$work/native-updated.json"
    if root_do test -e "$native_keys"; then root_do cat "$native_keys" | awk '{print}' >"$work/old-keys"; else : >"$work/old-keys"; fi
    awk '!/^[[:space:]]*(LEMONADE_API_KEY|LEMONADE_ADMIN_API_KEY|LEMONADE_ALLOWED_ORIGINS)[[:space:]]*=/' "$work/old-keys" >"$work/native-keys"
    printf '\nLEMONADE_API_KEY=%s\nLEMONADE_ADMIN_API_KEY=%s\n' "$api_key" "$admin_key" >>"$work/native-keys"
    printf '[Service]\nEnvironmentFile=%s\nUnsetEnvironment=LEMONADE_ALLOWED_ORIGINS\n' "$native_keys" >"$work/native-dropin"
    root_do install -d -m 750 -o lemonade -g lemonade "$(dirname "$native_config")"
    root_do install -d -m 755 "$(dirname "$native_dropin")"
    root_write "$work/native-updated.json" "$native_config" lemonade lemonade 600
    root_write "$work/native-keys" "$native_keys" root root 600
    root_write "$work/native-dropin" "$native_dropin" root root 644
    root_do systemctl daemon-reload
    root_do systemctl enable --now lemond.service
    # A running process is not necessarily listening yet. Wait for key rejection.
    local status='' attempt
    for attempt in {1..30}; do
        status=$(curl --noproxy '*' -s -o /dev/null -w '%{http_code}' --connect-timeout 1 --max-time 2 http://127.0.0.1:13305/v1/models || true)
        [[ $status == 401 ]] && break
        sleep 1
    done
    [[ $status == 401 ]] || fail 'Native Lemonade did not become ready with anonymous API rejection; inspect journalctl -u lemond.'
    status=$(printf 'header = "Authorization: Bearer %s"\n' "$api_key" | curl --noproxy '*' --config - -s -o /dev/null -w '%{http_code}' --max-time 10 http://127.0.0.1:13305/v1/models)
    [[ $status == 200 ]] || fail 'Native Lemonade did not accept the configured regular API key; check conflicting environment files.'
    status=$(printf 'header = "Authorization: Bearer %s"\n' "$admin_key" | curl --noproxy '*' --config - -s -o /dev/null -w '%{http_code}' --max-time 10 http://127.0.0.1:13305/v1/models)
    [[ $status == 200 ]] || fail 'Native Lemonade did not accept the configured admin key; check conflicting environment files.'
    unset api_key admin_key
}

# ---- Service replacement, reboot persistence and verification ----
unit_quote() {
    local value=$1
    value=${value//\\/\\\\}
    value=${value//\"/\\\"}
    value=${value//%/%%}
    value=${value//\$/\$\$}
    printf '"%s"' "$value"
}

prepare_container_replacement() {
    gateway_podman inspect lemongate >"$work/replacement.json"
    jq -e '.[0] |
        .HostConfig.NetworkMode == "host" and .Config.Cmd == ["run"] and
        ((.Config.User // "") | . == "" or . == "0" or . == "0:0") and
        ((.Config.Env // []) | all(test("^(PATH|container|HOME|HOSTNAME|TERM)="))) and
        ((.Config.Entrypoint // ["/usr/local/bin/lemongate"]) == ["/usr/local/bin/lemongate"]) and
        ((.HostConfig.Privileged // false) == false) and
        ((.HostConfig.ReadonlyRootfs // false) == false) and
        ((.HostConfig.CapAdd // []) | length == 0) and
        ((.HostConfig.Devices // []) | length == 0)' "$work/replacement.json" >/dev/null || fail 'Custom container settings; use the manual upgrade guide to retain them.'
    create_args=(create --name lemongate --network host)
    local mount source destination mode option
    while IFS= read -r mount; do
        destination=$(jq -er .Destination <<<"$mount")
        case $(jq -r .Type <<<"$mount") in
        volume) source=$(jq -er .Name <<<"$mount") ;;
        bind) source=$(jq -er .Source <<<"$mount") ;;
        *) fail 'Unsupported container mount; use the manual upgrade guide.' ;;
        esac
        [[ $source != *:* && $source != *$'\n'* && $destination == /* && $destination != *:* && $destination != *$'\n'* ]] || fail 'Ambiguous mount path; use the manual upgrade guide.'
        mode=$(jq -r '((.Mode // "" | split(",")) + (.Options // []) + (if .RW == false then ["ro"] else [] end)) | map(select(length > 0)) | unique | if index("ro") then map(select(. != "rw")) else . end | join(",")' <<<"$mount")
        while IFS= read -r option; do
            case $option in
            ro | rw | z | Z | private | rprivate | shared | rshared | slave | rslave | bind | rbind | nocopy | nosuid | nodev | noexec | '') ;;
            *) fail "Unsupported mount option '$option' at '$destination'; use the manual upgrade guide." ;;
            esac
        done < <(printf '%s\n' "$mode" | tr ',' '\n')
        create_args+=(-v "$source:$destination${mode:+:$mode}")
    done < <(jq -c '.[0].Mounts[]' "$work/replacement.json")
}

start_gateway() {
    if [[ $method == podman ]]; then
        if "$existing"; then
            prepare_container_replacement
            local candidate
            candidate="lemongate-previous-$(date -u +%Y%m%dT%H%M%SZ)-$$"
            gateway_podman rename lemongate "$candidate"
            old_container=$candidate
            gateway_podman "${create_args[@]}" "$image" run >/dev/null
        fi
        [[ $(gateway_podman inspect --format '{{.HostConfig.NetworkMode}}' lemongate) == host ]] || fail 'Replacement container must use host networking; refusing to start it.'
        cat >"$work/unit" <<EOF
# Managed by LemonGate install.sh
[Unit]
Description=LemonGate secure Lemonade portal
Wants=network-online.target
After=network-online.target
[Service]
Type=simple
ExecStart=$(unit_quote "$(command -v podman)") start --attach lemongate
ExecStop=$(unit_quote "$(command -v podman)") stop --ignore --time 10 lemongate
Restart=always
RestartSec=5
TimeoutStopSec=30
[Install]
WantedBy=default.target
EOF
        gateway_podman update --restart=no lemongate >/dev/null
    else
        started_new=true
        ln -s "$release_path" "$work/current"
        mv -Tf "$work/current" "$bundle_link"
        cat >"$work/unit" <<EOF
# Managed by LemonGate install.sh
[Unit]
Description=LemonGate secure Lemonade portal
Wants=network-online.target
After=network-online.target
[Service]
Type=simple
ExecStart=$(unit_quote "$bundle_link/bin/lemongate") run --state $(unit_quote "$base/state")
Restart=always
RestartSec=5
TimeoutStopSec=30
[Install]
WantedBy=default.target
EOF
    fi
    mkdir -p "$(dirname "$unit_file")"
    # shellcheck disable=SC2016 # Positional parameter belongs to the child shell.
    as_account lemongate "$gateway_home" sh -c 'umask 077; cat > "$1"' sh "$unit_file" <"$work/unit"
    gateway_systemctl daemon-reload
    started_new=true
    gateway_systemctl enable --now lemongate.service
    local ready=false attempt failure='Public CA export failed.'
    for ((attempt = 0; attempt < 30; attempt++)); do
        ready=false
        if [[ $method == podman ]]; then
            if gateway_podman exec lemongate /usr/local/bin/lemongate export-ca >"$work/root.crt" 2>"$work/readiness-error"; then ready=true; fi
        elif as_account lemongate "$gateway_home" "$bundle_link/bin/lemongate" export-ca --state "$base/state" >"$work/root.crt" 2>"$work/readiness-error"; then ready=true; fi
        failure='Public CA export failed.'
        if "$ready"; then
            local first authority connect host destination=127.0.0.1
            first=${origins%%,*}
            authority=${first#https://}
            # Loopback connect preserves the configured URL authority and certificate name.
            if [[ $authority == \[*\] ]]; then
                host=$authority
                connect=443
            elif [[ $authority == *:* ]]; then
                host=${authority%:*}
                connect=${authority##*:}
            else
                host=$authority
                connect=443
            fi
            if [[ $host == '[::1]' ]]; then destination='[::1]'; fi
            if curl --noproxy '*' --fail --silent --show-error --cacert "$work/root.crt" --connect-to "$host:$connect:$destination:$connect" \
                --connect-timeout 2 --max-time 5 "$first/ping/" >"$work/ping.json" 2>"$work/readiness-error"; then
                if jq -e '.status == "ok"' "$work/ping.json" >/dev/null 2>"$work/readiness-error"; then return; fi
                failure='HTTPS responded but /ping/ did not return the expected JSON.'
            else failure='CA-verified HTTPS request failed.'; fi
        fi
        sleep 1
    done
    printf 'Readiness check for %s/ping/: %s\n' "${origins%%,*}" "$failure" >&2
    cat "$work/readiness-error" >&2
    cp -p "$work/readiness-error" "$backup/readiness-error.txt"
    fail 'Gateway HTTPS readiness failed. Inspect the lemongate account user service and journal; your private backup is retained.'
}

finish_install() {
    mkdir -p "$config_home"
    printf '%s\n' "$version" >"$config_home/version.new"
    printf '%s\n' "$method" >"$config_home/install-method.new"
    mv "$config_home/version.new" "$config_home/version"
    mv "$config_home/install-method.new" "$config_home/install-method"
    if "$migrating"; then
        if [[ $method == podman ]]; then legacy_podman update --restart=no lemongate >/dev/null; fi
        printf '%s\n' "$legacy_user" >"$config_home/migrated-from"
        printf 'Previous %s installation is retained stopped; private migration backup: %s\n' "$legacy_user" "$backup"
    fi
    success=true
    rm -f "$config_home/install-pending"
    message "LemonGate $version is running ($method)."
    printf 'HTTPS address: %s\n' "${origins//,/$'\n'HTTPS address: }"
    printf 'Service: sudo -u lemongate env XDG_RUNTIME_DIR=/run/user/%s systemctl --user status lemongate\nPrivate backup: %s\n' "$(id -u lemongate)" "$backup"
    printf 'Trust the public CA on your laptop: https://github.com/%s/blob/main/docs/trust.md\n' "$REPOSITORY"
    printf 'Hostname aliases need LAN DNS or Avahi (.local); direct IP access needs neither. See docs/networking.md.\n'
    printf 'Permit your configured HTTPS TCP port through the LAN firewall; see docs/troubleshooting.md.\nRerun the same installer to upgrade or reinstall.\n'
    if [[ -n $old_container ]]; then printf 'Previous stopped container retained: %s (remove after checking browser/harness access).\n' "$old_container"; fi
}

on_exit() {
    local code=$?
    trap - EXIT
    unset api_key admin_key browser_password
    if [[ ${success:-false} != true && -n ${backup:-} ]]; then
        printf '\nInstallation did not complete. Private recovery backup: %s\n' "$backup" >&2
        if [[ ${native_changed:-false} == true ]]; then
            local name path
            root_do systemctl stop lemond.service || true
            for name in config keys dropin; do
                case $name in config) path=$native_config ;; keys) path=$native_keys ;; dropin) path=$native_dropin ;; esac
                if [[ -f $backup/no-native-$name ]]; then
                    root_do rm -f -- "$path"
                elif [[ -f $backup/native-$name ]]; then root_do cp -p --remove-destination -- "$backup/native-$name" "$path"; fi
            done
            root_do systemctl daemon-reload || true
            if ! "$native_was_enabled"; then root_do systemctl disable lemond.service || true; fi
            if "$native_was_running"; then root_do systemctl start lemond.service || true; fi
        fi
        # Do not run an old binary against possibly migrated state. Preserve both
        # containers/bundles and the stopped-state snapshot for explicit recovery.
        if [[ ${started_new:-false} == true ]]; then
            gateway_systemctl disable --now lemongate.service || true
            printf 'New gateway stopped. Use docs/upgrades.md to recover from the snapshot; state was not deleted.\n' >&2
        elif [[ ${gateway_stopped:-false} == true ]]; then
            if [[ $method == podman ]]; then
                if [[ -n ${old_container:-} ]]; then
                    gateway_podman rm --force --ignore lemongate >/dev/null || true
                    gateway_podman rename "$old_container" lemongate || true
                fi
                if [[ ${old_running:-false} == true ]]; then gateway_podman start lemongate >/dev/null || true; fi
            else
                if [[ ${old_running:-false} == true ]]; then gateway_systemctl start lemongate.service || true; fi
            fi
        fi
    fi
    if [[ ${success:-false} != true && -n ${fresh_backup:-} ]]; then printf 'Previous gateway archives retained: %s\n' "$fresh_backup" >&2; fi
    [[ -z ${work:-} ]] || rm -rf -- "$work"
    [[ -z ${stage:-} ]] || rm -rf -- "$stage"
    [[ -z ${setup:-} ]] || rm -rf -- "$setup"
    if [[ ${success:-false} != true && ${legacy_stopped:-false} == true ]]; then restore_legacy; fi
    exit "$code"
}

main() {
    legacy_user=${SUDO_USER:-}
    fresh=false
    while (($#)); do
        case $1 in
        --fresh)
            fresh=true
            shift
            ;;
        --migrate-user)
            [[ $# -ge 2 ]] || fail '--migrate-user requires an account name.'
            legacy_user=$2
            shift 2
            ;;
        *) fail 'Usage: install.sh [--fresh] [--migrate-user PREVIOUS_OWNER]' ;;
        esac
    done
    [[ $legacy_user != root && $legacy_user != lemongate ]] || legacy_user=''
    export LC_ALL=C
    set +x
    set +a
    export -n api_key admin_key browser_password confirmation
    umask 077
    preflight
    exec 3<>/dev/tty || fail 'An interactive terminal is required.'
    collect_settings
    root_do install -d -m 700 "$backup_root"
    exec 9>"${backup_root%/backups}/install.lock"
    flock -n 9 || fail 'Another installer is running.'
    work=$(mktemp -d "${backup_root%/backups}/.install.XXXXXXXX")
    success=false native_changed=false started_new=false gateway_stopped=false backup='' old_container='' stage='' setup='' legacy_stopped=false fresh_backup=''
    trap on_exit EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM HUP
    if "$fresh"; then archive_for_fresh_install; fi
    prepare_account
    as_account lemongate "$gateway_home" mkdir -p "$base" "$(dirname "$unit_file")"
    root_do install -d -m 700 "$config_home"
    root_do install -d -m 755 "$release_root"
    choose_method
    stage_release
    backup_installation
    if "$migrating"; then import_legacy; fi
    if ! "$existing"; then
        printf '%s\n' "$backup" >"$config_home/install-pending"
        initialise_state
        # The pending marker blocks upgrades until first-time native setup passes.
        printf '%s\n' "$method" >"$config_home/install-method"
    fi
    read_origins
    if ! "$existing"; then configure_native; fi
    start_gateway
    finish_install
}

if [[ ${BASH_SOURCE[0]:-} == "$0" || -z ${BASH_SOURCE[0]:-} ]]; then main "$@"; fi

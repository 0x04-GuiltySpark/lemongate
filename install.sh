#!/usr/bin/env bash
# Run as your normal Linux user. All prompts use the terminal, including curl | bash.
set -euo pipefail

REPOSITORY=0x04-GuiltySpark/lemongate
IMAGE_NAME=ghcr.io/0x04-guiltyspark/lemongate
NATIVE_GUIDE=https://lemonade-server.ai/docs/guide/install/linux/

fail() {
    printf 'LemonGate: %s\n' "$*" >&2
    exit 1
}
message() { printf '\n%s\n' "$*"; }

# ---- Read-only discovery and prompts (before sudo or installation) ----
preflight() {
    [[ $(uname -s) == Linux ]] || fail 'This installer requires native Linux with systemd.'
    [[ $(id -u) != 0 ]] || fail 'Run as your normal user, without sudo; the installer requests sudo when needed.'
    for tool in curl systemctl sudo loginctl tar sha256sum mktemp flock awk hostname grep install; do
        command -v "$tool" >/dev/null || fail "Required command missing: $tool"
    done
    systemctl --user show-environment >/dev/null 2>&1 || fail 'No user systemd manager. Log in directly via SSH/console as the installing user, then retry.'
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
    base=${XDG_DATA_HOME:-$HOME/.local/share}/lemongate
    config_home=${XDG_CONFIG_HOME:-$HOME/.config}/lemongate
    unit_file=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/lemongate.service
    native_config=/var/lib/lemonade/config.json
    native_keys=/etc/lemond.keys.env
    native_dropin=/etc/systemd/system/lemond.service.d/90-lemongate.conf
    [[ ! -e $config_home/install-pending ]] || fail "A previous first-time setup did not complete. Recovery backup is recorded in $config_home/install-pending. Follow docs/linux-server.md to finish native configuration, then remove that marker and rerun."
    method='' existing=false
    if [[ -f $config_home/install-method ]]; then
        IFS= read -r method <"$config_home/install-method"
        [[ $method == podman || $method == binary ]] || fail 'Invalid saved installation method; inspect your private installer metadata.'
        existing=true
    fi
    if command -v podman >/dev/null; then
        if podman container exists lemongate; then
            [[ $method != binary ]] || fail 'Both binary and Podman installations exist. Resolve the duplicate before upgrading.'
            method=podman existing=true
        else
            local code=$?
            [[ $code == 1 ]] || fail 'Podman could not inspect containers; fix rootless Podman before retrying.'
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
        [[ -x $base/current/bin/lemongate && -f $base/state/config.json ]] || fail 'The binary installation is incomplete; restore its current bundle/state from backup.'
    fi
    if [[ -z $method && -e $base/state/config.json ]]; then fail 'Existing binary state found without metadata; use the manual guide to recover it.'; fi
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

collect_settings() {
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
    dnf) sudo dnf install -y "$@" ;;
    apt)
        sudo apt-get update
        sudo apt-get install -y "$@"
        ;;
    pacman) sudo pacman -S --needed --noconfirm "$@" ;;
    zypper) sudo zypper --non-interactive install "$@" ;;
    *) fail "Install these prerequisites with your distro package manager, then rerun: $*" ;;
    esac
}

choose_method() {
    command -v jq >/dev/null || install_packages jq
    if [[ -z $method ]]; then
        method=binary
        if [[ $arch == amd64 ]]; then
            if [[ $package_manager == apt ]] && ! command -v podman >/dev/null; then sudo apt-get update; fi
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
        [[ $arch == amd64 ]] || fail 'This Podman image supports amd64 only; do not change methods silently.'
        podman info >/dev/null || fail 'Rootless Podman is unavailable; fix its user namespace/runtime configuration, then rerun.'
        if "$existing"; then podman container clone --help >/dev/null || fail 'Upgrade Podman to a version supporting container clone first.'; fi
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
        podman pull "$image"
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
    mkdir -p "$base/releases"
    stage=$(mktemp -d "$base/releases/.stage.XXXXXXXX")
    tar -xzf "$work/$name" -C "$stage" --no-same-owner --no-same-permissions
    for entry in lemongate lemongate-adapter authcrunch; do
        [[ -f $stage/$prefix/bin/$entry && ! -L $stage/$prefix/bin/$entry ]] || fail "Bundle missing $entry"
        chmod 755 "$stage/$prefix/bin/$entry"
    done
    release_path="$base/releases/${version}-$(basename "$stage")"
    mv "$stage/$prefix" "$release_path"
    rmdir "$stage"
    stage=
}

# ---- Private backups, state setup and native service configuration ----
backup_installation() {
    backup=$(mktemp -d "$base/backups/$(date -u +%Y%m%dT%H%M%SZ)-XXXXXXXX")
    if [[ -f $unit_file ]]; then cp -p "$unit_file" "$backup/lemongate.service"; fi
    if "$existing"; then
        if [[ $method == podman ]]; then
            podman inspect lemongate >"$backup/container.json"
            jq -er '.[0].Image' "$backup/container.json" >"$backup/previous-image.txt"
            jq -e '.[0].HostConfig.NetworkMode == "host" and .[0].Config.Cmd == ["run"]' "$backup/container.json" >/dev/null || fail 'Custom container network/command; use the manual upgrade guide.'
            state_mount=$(jq -er '.[0].Mounts | map(select(.Destination == "/state")) | if length == 1 then .[0] else error("state mount missing/ambiguous") end' "$backup/container.json")
            podman cp lemongate:/state/config.json "$work/gateway-config.json"
            jq -e '.tls == "internal"' "$work/gateway-config.json" >/dev/null || fail 'Custom TLS deployment: use the manual guide to preserve its certificate workflow.'
            old_running=$(jq -r '.[0].State.Running' "$backup/container.json")
            if [[ -f $unit_file ]]; then systemctl --user stop lemongate.service; fi
            gateway_stopped=true
            podman stop --ignore lemongate >/dev/null
            if [[ $(jq -r .Type <<<"$state_mount") == volume ]]; then
                podman volume export --output "$backup/state.tar" "$(jq -er .Name <<<"$state_mount")"
            elif [[ $(jq -r .Type <<<"$state_mount") == bind ]]; then
                tar -C "$(jq -er .Source <<<"$state_mount")" -cpf "$backup/state.tar" .
            else fail 'Unsupported state mount type; use the manual guide.'; fi
        else
            jq -e '.tls == "internal"' "$base/state/config.json" >/dev/null || fail 'Custom TLS deployment: use the manual upgrade guide.'
            readlink -f "$base/current" >"$backup/previous-bundle.txt"
            if systemctl --user is-active --quiet lemongate.service; then old_running=true; else old_running=false; fi
            gateway_stopped=true
            if [[ -f $unit_file ]]; then systemctl --user stop lemongate.service; fi
            flock -n "$base/state/.run.lock" tar -C "$base/state" -cpf "$backup/state.tar" .
        fi
        tar -tf "$backup/state.tar" >/dev/null
    fi
}

initialise_state() {
    printf '%s' "$admin_key" >"$work/admin-key"
    printf '%s' "$browser_password" >"$work/browser-password"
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
        podman volume create lemongate-state >/dev/null
        podman run --rm --network host --hostname "$server_name" \
            -v lemongate-state:/state -v "$work:/setup:ro,Z" "$image" \
            "${args[@]}" --admin-key-file /setup/admin-key --password-file /setup/browser-password
        podman create --name lemongate --network host -v lemongate-state:/state "$image" run >/dev/null
    else
        "$release_path/bin/lemongate" "${args[@]}" --state "$base/state" \
            --admin-key-file "$work/admin-key" --password-file "$work/browser-password"
        # Retain a usable bundle reference if native configuration needs recovery.
        ln -s "$release_path" "$work/current"
        mv -Tf "$work/current" "$base/current"
    fi
    rm -f "$work/admin-key" "$work/browser-password"
    unset browser_password
}

read_origins() {
    if [[ $method == podman ]]; then
        if "$existing"; then
            # A stopped container can still be cloned with all its original mounts.
            podman cp lemongate:/state/config.json "$work/gateway-config.json"
            origins=$(jq -er '[.origin] + (.aliases // []) | join(",")' "$work/gateway-config.json")
        else
            origins=$(podman run --rm --network host -v lemongate-state:/state "$image" origins)
        fi
    else
        origins=$("$release_path/bin/lemongate" origins --state "$base/state")
    fi
    [[ -n $origins && $origins != *$'\n'* ]] || fail 'No valid saved HTTPS origins.'
}

root_write() {
    local source=$1 target=$2 owner=$3 group=$4 mode=$5 temp
    [[ ! -L $target ]] || fail "Refusing to replace symlink: $target"
    temp=$(sudo mktemp "${target}.lemongate.XXXXXXXX")
    sudo install -m "$mode" -o "$owner" -g "$group" "$source" "$temp"
    sudo mv -f -- "$temp" "$target"
}

configure_native() {
    local path name
    sudo systemctl is-active --quiet lemond.service && native_was_running=true || native_was_running=false
    sudo systemctl is-enabled --quiet lemond.service && native_was_enabled=true || native_was_enabled=false
    native_changed=true
    sudo systemctl stop lemond.service
    for name in config keys dropin; do
        case $name in config) path=$native_config ;; keys) path=$native_keys ;; dropin) path=$native_dropin ;; esac
        sudo test ! -L "$path" || fail "Refusing native configuration symlink: $path"
        if sudo test -e "$path"; then
            sudo test -f "$path" || fail "Native configuration is not a regular file: $path"
            sudo cp -p -- "$path" "$backup/native-$name"
        else touch "$backup/no-native-$name"; fi
    done
    if sudo test -e "$native_config"; then sudo cat "$native_config" | jq . >"$work/native.json"; else printf '{}\n' >"$work/native.json"; fi
    jq -e 'type == "object" and ((.allowed_origins // "") | type == "string")' "$work/native.json" >/dev/null || fail 'Native config must be a JSON object with string allowed_origins.'
    jq --arg origins "$origins" '. + {host:"127.0.0.1",port:13305,allowed_origins:([((.allowed_origins // "") | split(",")[] | select(length > 0 and . != "*")),($origins | split(",")[])] | unique | join(","))}' "$work/native.json" >"$work/native-updated.json"
    if sudo test -e "$native_keys"; then sudo cat "$native_keys" | awk '{print}' >"$work/old-keys"; else : >"$work/old-keys"; fi
    awk '!/^[[:space:]]*(LEMONADE_API_KEY|LEMONADE_ADMIN_API_KEY|LEMONADE_ALLOWED_ORIGINS)[[:space:]]*=/' "$work/old-keys" >"$work/native-keys"
    printf '\nLEMONADE_API_KEY=%s\nLEMONADE_ADMIN_API_KEY=%s\n' "$api_key" "$admin_key" >>"$work/native-keys"
    printf '[Service]\nEnvironmentFile=%s\nUnsetEnvironment=LEMONADE_ALLOWED_ORIGINS\n' "$native_keys" >"$work/native-dropin"
    sudo install -d -m 750 -o lemonade -g lemonade "$(dirname "$native_config")"
    sudo install -d -m 755 "$(dirname "$native_dropin")"
    root_write "$work/native-updated.json" "$native_config" lemonade lemonade 600
    root_write "$work/native-keys" "$native_keys" root root 600
    root_write "$work/native-dropin" "$native_dropin" root root 644
    sudo systemctl daemon-reload
    sudo systemctl enable --now lemond.service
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

start_gateway() {
    if [[ $method == podman ]]; then
        if "$existing"; then
            local candidate
            candidate="lemongate-previous-$(date -u +%Y%m%dT%H%M%SZ)-$$"
            podman rename lemongate "$candidate"
            old_container=$candidate
            podman container clone "$old_container" lemongate "$image" >/dev/null
        fi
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
        podman update --restart=no lemongate >/dev/null
    else
        started_new=true
        ln -s "$release_path" "$work/current"
        mv -Tf "$work/current" "$base/current"
        cat >"$work/unit" <<EOF
# Managed by LemonGate install.sh
[Unit]
Description=LemonGate secure Lemonade portal
Wants=network-online.target
After=network-online.target
[Service]
Type=simple
ExecStart=$(unit_quote "$base/current/bin/lemongate") run --state $(unit_quote "$base/state")
Restart=always
RestartSec=5
TimeoutStopSec=30
[Install]
WantedBy=default.target
EOF
    fi
    mkdir -p "$(dirname "$unit_file")"
    install -m 600 "$work/unit" "$unit_file"
    sudo loginctl enable-linger "$(id -un)"
    systemctl --user daemon-reload
    started_new=true
    systemctl --user enable --now lemongate.service
    local ready=false attempt
    for ((attempt = 0; attempt < 30; attempt++)); do
        if [[ $method == podman ]]; then
            if podman exec lemongate /usr/local/bin/lemongate export-ca >"$work/root.crt" 2>/dev/null; then ready=true; fi
        elif "$base/current/bin/lemongate" export-ca --state "$base/state" >"$work/root.crt" 2>/dev/null; then ready=true; fi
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
                --connect-timeout 2 --max-time 5 "$first/ping/" >"$work/ping.json" 2>/dev/null && jq -e '.status == "ok"' "$work/ping.json" >/dev/null; then return; fi
        fi
        sleep 1
    done
    fail 'Gateway HTTPS readiness failed. Inspect systemctl --user status lemongate and its journal; your private backup is retained.'
}

finish_install() {
    mkdir -p "$config_home"
    printf '%s\n' "$version" >"$config_home/version.new"
    printf '%s\n' "$method" >"$config_home/install-method.new"
    mv "$config_home/version.new" "$config_home/version"
    mv "$config_home/install-method.new" "$config_home/install-method"
    success=true
    rm -f "$config_home/install-pending"
    message "LemonGate $version is running ($method)."
    printf 'HTTPS address: %s\n' "${origins//,/$'\n'HTTPS address: }"
    printf 'Service: systemctl --user status lemongate\nPrivate backup: %s\n' "$backup"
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
            sudo systemctl stop lemond.service || true
            for name in config keys dropin; do
                case $name in config) path=$native_config ;; keys) path=$native_keys ;; dropin) path=$native_dropin ;; esac
                if [[ -f $backup/no-native-$name ]]; then
                    sudo rm -f -- "$path"
                elif [[ -f $backup/native-$name ]]; then sudo cp -p --remove-destination -- "$backup/native-$name" "$path"; fi
            done
            sudo systemctl daemon-reload || true
            if ! "$native_was_enabled"; then sudo systemctl disable lemond.service || true; fi
            if "$native_was_running"; then sudo systemctl start lemond.service || true; fi
        fi
        # Do not run an old binary against possibly migrated state. Preserve both
        # containers/bundles and the stopped-state snapshot for explicit recovery.
        if [[ ${started_new:-false} == true ]]; then
            systemctl --user disable --now lemongate.service || true
            printf 'New gateway stopped. Use docs/upgrades.md to recover from the snapshot; state was not deleted.\n' >&2
        elif [[ ${gateway_stopped:-false} == true ]]; then
            if [[ $method == podman ]]; then
                if [[ -n ${old_container:-} ]]; then
                    podman rm --force --ignore lemongate >/dev/null || true
                    podman rename "$old_container" lemongate || true
                fi
                if [[ ${old_running:-false} == true ]]; then podman start lemongate >/dev/null || true; fi
            else
                if [[ ${old_running:-false} == true ]]; then systemctl --user start lemongate.service || true; fi
            fi
        fi
    fi
    [[ -z ${work:-} ]] || rm -rf -- "$work"
    [[ -z ${stage:-} ]] || rm -rf -- "$stage"
    exit "$code"
}

main() {
    [[ $# == 0 ]] || fail 'No arguments are needed. Rerun to upgrade an existing installation.'
    export LC_ALL=C
    set +x
    set +a
    export -n api_key admin_key browser_password confirmation
    umask 077
    preflight
    exec 3<>/dev/tty || fail 'An interactive terminal is required.'
    collect_settings
    message 'Sudo is required for distro packages, native Lemonade configuration and reboot persistence.'
    sudo -v
    mkdir -p "$base/backups" "$config_home"
    exec 9>"$config_home/install.lock"
    flock -n 9 || fail 'Another installer is running.'
    work=$(mktemp -d "$base/.install.XXXXXXXX")
    success=false native_changed=false started_new=false gateway_stopped=false backup='' old_container='' stage=''
    trap on_exit EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM HUP
    choose_method
    stage_release
    backup_installation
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

#!/bin/bash

red='\033[0;31m'
green='\033[0;32m'
blue='\033[0;34m'
yellow='\033[0;33m'
plain='\033[0m'

xsui_folder="${XSUI_MAIN_FOLDER:=/usr/local/xs-ui}"
xsui_service="${XSUI_SERVICE:=/etc/systemd/system}"

# Don't edit this config
b_source="${BASH_SOURCE[0]}"
while [ -h "$b_source" ]; do
    b_dir="$(cd -P "$(dirname "$b_source")" > /dev/null 2>&1 && pwd || pwd -P)"
    b_source="$(readlink "$b_source")"
    [[ $b_source != /* ]] && b_source="$b_dir/$b_source"
done
cur_dir="$(cd -P "$(dirname "$b_source")" > /dev/null 2>&1 && pwd || pwd -P)"
script_name=$(basename "$0")

# Check command exist function
_command_exists() {
    type "$1" &> /dev/null
}

# Fail, log and exit script function
_fail() {
    local msg=${1}
    echo -e "${red}${msg}${plain}"
    exit 2
}

# Records this run's outcome for the panel's web updater to poll, since it
# launches this script detached and has no other way to learn whether it
# finished. Written to a fixed path outside XSUI_MAIN_FOLDER so it survives
# the update regardless of what happens to that folder. The EXIT trap below
# covers every exit path in this file, including the bare `exit 1`/`exit 2`
# calls that don't go through _fail.
xsui_update_run_id="${XSUI_UPDATE_RUN_ID:-0}"
[[ "${xsui_update_run_id}" =~ ^[0-9]+$ ]] || xsui_update_run_id="0"
xsui_update_status_file="${XSUI_UPDATE_STATUS_FILE:-/etc/xs-ui/update-status.json}"

_write_update_status() {
    local state="$1"
    local exit_code="$2"
    local status_dir
    status_dir="$(dirname "${xsui_update_status_file}")"
    mkdir -p "${status_dir}" > /dev/null 2>&1
    local tmp_file="${xsui_update_status_file}.tmp.$$"
    printf '{"runId":"%s","state":"%s","exitCode":%s,"finishedAt":%s}\n' \
        "${xsui_update_run_id}" "${state}" "${exit_code}" "$(date +%s)" > "${tmp_file}" 2> /dev/null
    mv -f "${tmp_file}" "${xsui_update_status_file}" > /dev/null 2>&1
}

_report_update_exit() {
    local code=$?
    if [[ "${code}" -eq 0 ]]; then
        _write_update_status "success" "0"
    else
        _write_update_status "failed" "${code}"
    fi
}
trap _report_update_exit EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

# check root
[[ $EUID -ne 0 ]] && _fail "致命错误：请使用 root 权限运行此脚本。"

if _command_exists curl; then
    curl_bin=$(which curl)
else
    _fail "错误：未找到命令 'curl'。"
fi
# The panel sets XSUI_UPDATE_PROXY to its egress bridge's socks5h URL for the GitHub downloads.
# The IP lookups use plain curl so they still report this server's own address.
[[ -n "${XSUI_UPDATE_PROXY}" ]] && curl_bin="${curl_bin} --proxy ${XSUI_UPDATE_PROXY}"

# Check OS and set release variable
if [[ -f /etc/os-release ]]; then
    source /etc/os-release
    release=$ID
elif [[ -f /usr/lib/os-release ]]; then
    source /usr/lib/os-release
    release=$ID
else
    _fail "无法检测系统发行版，请联系作者！"
fi
echo "当前系统发行版：$release"

arch() {
    case "$(uname -m)" in
        x86_64 | x64 | amd64) echo 'amd64' ;;
        i*86 | x86) echo '386' ;;
        armv8* | armv8 | arm64 | aarch64) echo 'arm64' ;;
        armv7* | armv7 | arm) echo 'armv7' ;;
        armv6* | armv6) echo 'armv6' ;;
        armv5* | armv5) echo 'armv5' ;;
        s390x) echo 's390x' ;;
        *) echo -e "${red}不支持的 CPU 架构！${plain}" && rm -f "${cur_dir}/${script_name}" > /dev/null 2>&1 && exit 2 ;;
    esac
}

echo "架构: $(arch)"

gen_random_string() {
    local length="$1"
    openssl rand -base64 $((length * 2)) \
        | tr -dc 'a-zA-Z0-9' \
        | head -c "$length"
}

xsui_env_file_path() {
    case "${release}" in
        ubuntu | debian | armbian)
            echo "/etc/default/xs-ui"
            ;;
        arch | manjaro | parch | alpine)
            echo "/etc/conf.d/xs-ui"
            ;;
        *)
            echo "/etc/sysconfig/xs-ui"
            ;;
    esac
}

load_xsui_env() {
    local env_file
    env_file="$(xsui_env_file_path)"
    if [[ -r "$env_file" ]]; then
        set -a
        # shellcheck disable=SC1090
        source "$env_file"
        set +a
    fi
}

install_base() {
    echo -e "${green}正在更新并安装依赖包...${plain}"
    case "${release}" in
        ubuntu | debian | armbian)
            apt-get update > /dev/null 2>&1 && apt-get install -y -q cron curl tar tzdata socat openssl > /dev/null 2>&1
            ;;
        fedora | amzn | virtuozzo | rhel | almalinux | rocky | ol)
            dnf makecache -y > /dev/null 2>&1 && dnf install -y -q cronie curl tar tzdata socat openssl > /dev/null 2>&1
            ;;
        centos)
            if [[ "${VERSION_ID}" =~ ^7 ]]; then
                yum makecache -y > /dev/null 2>&1 && yum install -y -q cronie curl tar tzdata socat openssl > /dev/null 2>&1
            else
                dnf makecache -y > /dev/null 2>&1 && dnf install -y -q cronie curl tar tzdata socat openssl > /dev/null 2>&1
            fi
            ;;
        arch | manjaro | parch)
            pacman -Sy --noconfirm cronie curl tar tzdata socat openssl > /dev/null 2>&1
            ;;
        opensuse-tumbleweed | opensuse-leap)
            zypper refresh > /dev/null 2>&1 && zypper -q install -y cron curl tar timezone socat openssl > /dev/null 2>&1
            ;;
        alpine)
            apk update > /dev/null 2>&1 && apk add dcron curl tar tzdata socat openssl > /dev/null 2>&1
            ;;
        *)
            apt-get update > /dev/null 2>&1 && apt install -y -q cron curl tar tzdata socat openssl > /dev/null 2>&1
            ;;
    esac
}

config_after_update() {
    local panel_needs_restart=0

    echo -e "${yellow}xs-ui 配置信息:${plain}"
    ${xsui_folder}/xs-ui setting -show true
    ${xsui_folder}/xs-ui migrate

    # Properly detect empty cert by checking if cert: line exists and has content after it
    local existing_cert=$(${xsui_folder}/xs-ui setting -getCert true 2> /dev/null | grep 'cert:' | awk -F': ' '{print $2}' | tr -d '[:space:]')
    local settings existing_webBasePath
    if ! settings=$("${xsui_folder}/xs-ui" setting -show true) ||
        ! existing_webBasePath=$(printf '%s\n' "$settings" | awk '
            /^get .* failed, error info:/ { failed = 1 }
            /^hasDefaultCredential: (true|false)$/ { credentials++ }
            /^port: [0-9]+$/ { ports++ }
            /^webBasePath:/ { paths++; sub(/^webBasePath: ?/, ""); path = $0 }
            END {
                if (failed || credentials != 1 || ports != 1 || paths != 1 || (path != "" && path !~ /^\//)) exit 1
                print path
            }'); then
        echo -e "${red}无法读取 webBasePath，保持现有设置不变 (Unable to read webBasePath)。${plain}" >&2
        return 1
    fi
    existing_webBasePath=${existing_webBasePath#/}
    local existing_port=$(printf '%s\n' "$settings" | awk '/^port: / {print $2}')

    # Get server IP
    local URL_lists=(
        "https://api4.ipify.org"
        "https://ipv4.icanhazip.com"
        "https://v4.api.ipinfo.io/ip"
        "https://ipv4.myexternalip.com/raw"
        "https://4.ident.me"
        "https://check-host.net/ip"
    )
    local server_ip=""
    for ip_address in "${URL_lists[@]}"; do
        local response=$(curl -s -w "\n%{http_code}" --max-time 3 "${ip_address}" 2> /dev/null)
        local http_code=$(echo "$response" | tail -n1)
        local ip_result=$(echo "$response" | head -n-1 | tr -d '[:space:]"')
        if [[ "${http_code}" == "200" && "${ip_result}" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
            server_ip="${ip_result}"
            break
        fi
    done

    # Only used to print the access URL; never prompt, the web updater has no TTY.
    if [[ -z "$server_ip" ]]; then
        server_ip=$(hostname -I 2> /dev/null | awk '{print $1}')
        server_ip="${server_ip:-<server-ip>}"
    fi

    # Only an unset or default root path needs initialization.
    if [[ -z "$existing_webBasePath" ]]; then
        echo -e "${yellow}WebBasePath 缺失或设置为根路径，正在生成新的...${plain}"
        local config_webBasePath=$(gen_random_string 18)
        ${xsui_folder}/xs-ui setting -webBasePath "${config_webBasePath}"
        existing_webBasePath="${config_webBasePath}"
        panel_needs_restart=1
        echo -e "${green}新的 WebBasePath: ${config_webBasePath}${plain}"
    fi

    # An update only updates the panel: TLS stays exactly as configured. Set it up
    # explicitly from the xs-ui menu (SSL Certificate Management).
    local access_scheme="http" access_host="${server_ip}"
    if [[ -n "$existing_cert" ]]; then
        access_scheme="https"
        access_host=$(basename "$(dirname "$existing_cert")")
    fi
    echo ""
    echo -e "${green}═══════════════════════════════════════════${plain}"
    echo -e "${green}               面板访问信息                ${plain}"
    echo -e "${green}═══════════════════════════════════════════${plain}"
    echo -e "${green}访问地址 (Access URL): ${access_scheme}://${access_host}:${existing_port}/${existing_webBasePath}${plain}"
    echo -e "${green}═══════════════════════════════════════════${plain}"
    if [[ -z "$existing_cert" ]]; then
        echo -e "${yellow}未配置 SSL 证书，面板通过 HTTP 提供服务。${plain}"
        echo -e "${yellow}请运行 'xs-ui' 并选择 SSL 证书管理进行配置。${plain}"
    fi

    if [[ "$panel_needs_restart" -eq 1 ]]; then
        echo -e "${yellow}正在重启面板以应用新的 Web 基础路径...${plain}"
        systemctl restart xs-ui 2> /dev/null || rc-service xs-ui restart 2> /dev/null
    fi
}

# Delegate only to releases that can honor and persist the administrator's choice.
setup_fail2ban() {
    if [[ ! -x /usr/bin/xs-ui ]] || ! grep -Fq 'setup_fail2ban_for_lifecycle()' /usr/bin/xs-ui; then
        echo -e "${yellow}此版本不支持持久化的 IP 限制策略，跳过自动配置。${plain}"
        return 0
    fi
    if ! /usr/bin/xs-ui setup-fail2ban update; then
        echo -e "${yellow}Fail2ban 配置未完成，请使用 IP 限制菜单检查其配置。${plain}"
    fi
    return 0
}

# The hardened unit makes /usr, /boot, /efi and /etc read-only. The panel's own
# updater is expected to escape that sandbox by running this script through a
# transient systemd-run unit; when systemd-run is unavailable it starts this
# script as a plain child instead, and that child inherits the sandbox and then
# cannot write anything this update needs. Say so once, up front, instead of
# dying partway through with "Failed to download xs-ui".
require_writable_update_paths() {
    local dir probe
    for dir in "${xsui_folder%/*}" "/usr/bin"; do
        [[ -n "$dir" && -d "$dir" ]] || continue
        probe="${dir}/.xs-ui-write-test.$$"
        # A real write test rather than [[ -w ]]: this runs as root, where a
        # permission bit means little and the test only reflects the file mode
        # and the mount flags, not an immutable attribute or a full filesystem.
        if ! : > "$probe" 2> /dev/null; then
            _fail "错误：${dir} 对当前进程不可写（只读挂载、属性限制或文件系统已满）。面板的备用更新器无法在加固后的 systemd 沙箱内运行；请从面板 UI 更新（使用 systemd-run），或在 shell 中运行 'xs-ui update'。"
        fi
        rm -f "$probe"
    done
}

# Major version of the local systemd, 0 when it cannot be determined. The
# SystemCallFilter=@system-service group only exists from systemd 239 on (other
# @-named groups exist since 231); on older versions an unknown group is not
# ignored safely, the filter stays in force and leaves a whitelist the panel
# cannot run under.
_xsui_systemd_major_version() {
    local version=""
    if command -v systemctl > /dev/null 2>&1; then
        version="$(systemctl --version 2>/dev/null | awk 'NR == 1 {print $2}')"
    fi
    if [[ ! "$version" =~ ^[0-9]+$ ]]; then
        echo 0
        return 0
    fi
    echo "$version"
}

# The shipped units list hardening that older systemd does not know: the
# directive is logged and ignored at load time rather than rejected, so the
# panel still starts, only without that protection. Each entry is the systemd
# release that introduced the directive (systemd.exec(5)); everything else in
# the unit predates the oldest systemd install.sh supports (CentOS 7 has 219).
# SystemCallFilter= is listed because the drop-in only writes it from 239 on.
_xsui_warn_unsupported_hardening() {
    local version entry missing=""
    version="$(_xsui_systemd_major_version)"
    [[ "$version" -gt 0 ]] || return 0
    for entry in RestrictRealtime:231 ReadWritePaths:231 ProtectKernelTunables:232 \
        ProtectKernelModules:232 RestrictNamespaces:233 LockPersonality:235 \
        SystemCallFilter:239 ProtectHostname:242 RestrictSUIDSGID:242 \
        ProtectKernelLogs:244 ProtectClock:245; do
        if [[ "$version" -lt "${entry##*:}" ]]; then
            missing="${missing:+$missing, }${entry%%:*} (${entry##*:})"
        fi
    done
    [[ -n "$missing" ]] || return 0
    echo -e "${yellow}注意：systemd ${version} 会忽略 xs-ui.service 中的部分加固项，面板仍可启动。${plain}"
    echo "      未生效，需要更新的 systemd: ${missing}。"
    if [[ "$version" -lt 231 ]]; then
        echo "      面板目录通过 ReadWriteDirectories=（本脚本安装的别名）保持可写。"
    fi
    echo "      其余加固项仍然生效，升级 systemd 后可应用上述项。"
    return 0
}

# ProtectSystem=full makes /usr, /boot, /efi and /etc read-only. ProtectSystem=
# strict would make the whole hierarchy read-only (only the kernel API
# filesystems stay as they are), and that would break the panel's own use of
# /tmp. The panel's stores are configurable (XSUI_DB_FOLDER, XSUI_LOG_FOLDER,
# XSUI_BIN_FOLDER), and XSUI_MAIN_FOLDER is the folder install.sh/update.sh place
# the files in -- the unit's WorkingDirectory on a stock install, and what a
# relative XSUI_BIN_FOLDER is resolved against. So a hard-coded list in the unit
# either misses a relocated store -- the panel then cannot write its own SQLite
# database and sits in a Restart=on-failure loop -- or forces the operator to
# edit a file that every install/update overwrites from the release tarball.
# install.sh and update.sh therefore regenerate the drop-in from the folders
# actually in use, and the unit's own ReadWritePaths only carry the
# plain-install defaults. A relocated store means re-running install or update:
# the drop-in is only written here.
_xsui_service_write_paths_dropin() {
    # $1 is the env file to resolve the XSUI_* folders from; callers pass nothing
    # and get the OS-specific path the unit itself uses.
    local env_file="${1:-}"
    local dropin_dir dropin temp_file
    local db_folder log_folder bin_folder main_folder
    local path line="" whitespace_paths="" seen_paths="" escaped_path

    if [[ -z "$env_file" ]]; then
        env_file="$(xsui_env_file_path)"
    fi
    if [[ -r "$env_file" ]]; then
        set -a
        # shellcheck disable=SC1090
        source "$env_file"
        set +a
    fi

    # XSUI_* wins over the script's own default: the unit hands that same env
    # file to the panel through EnvironmentFile=, so these are the folders it
    # will actually use.
    main_folder="${XSUI_MAIN_FOLDER:-${xsui_folder}}"
    db_folder="${XSUI_DB_FOLDER:-/etc/xs-ui}"
    log_folder="${XSUI_LOG_FOLDER:-/var/log/xs-ui}"
    # An empty XSUI_BIN_FOLDER resolves to "bin" relative to the panel's working
    # directory, which the unit sets to the main folder.
    bin_folder="${XSUI_BIN_FOLDER:-bin}"
    if [[ "$bin_folder" != /* ]]; then
        bin_folder="${main_folder%/}/${bin_folder#./}"
    fi

    for path in "$db_folder" "$log_folder" "$bin_folder" "$main_folder"; do
        [[ "$path" == /* ]] || continue
        # ReadWritePaths= is a whitespace-separated list, and a folder whose
        # name contains whitespace cannot be written into it without relying on
        # quoting. A wrong entry makes systemd reject the whole drop-in and the
        # panel would not start, so leave such a folder out and say so instead.
        if [[ "$path" != "${path//[[:space:]]/}" ]]; then
            whitespace_paths="${whitespace_paths:+$whitespace_paths }$path"
            continue
        fi
        case " $seen_paths " in
            *" $path "*) continue ;;
        esac
        seen_paths="${seen_paths}${seen_paths:+ }$path"
        # systemd expands %-specifiers in unit files, so a folder name carrying
        # a literal % has to be written as %%, or the entry stops naming the
        # folder systemd is meant to keep writable.
        escaped_path="${path//%/%%}"
        line="${line} -${escaped_path}"
    done
    if [[ -n "$whitespace_paths" ]]; then
        echo "警告：以下目录包含空白字符，未加入" >&2
        echo "         10-xsui-sandbox.conf: $whitespace_paths" >&2
        echo "         在该单元的沙箱下，面板无法写入这些目录。" >&2
    fi
    line="${line# }"
    [[ -n "$line" ]] || return 1

    dropin_dir="${xsui_service}/xs-ui.service.d"
    dropin="${dropin_dir}/10-xsui-sandbox.conf"
    temp_file="${dropin}.tmp.$$"

    mkdir -p "$dropin_dir" || return 1
    cat > "$temp_file" << EOF
# Regenerated by install.sh/update.sh on every install and update: edits here
# are lost, and the list only reflects the XSUI_* variables read from
# ${env_file} at that moment. Re-run install/update after moving a store.
# It lists the folders the panel writes to. Put local additions in their own
# drop-in, for example 20-xs-ui-local.conf, which nothing here touches.
[Service]
ReadWritePaths=${line}
ReadWriteDirectories=${line}
EOF
    if [[ "$(_xsui_systemd_major_version)" -ge 239 ]]; then
        cat >> "$temp_file" << 'EOF'
# @system-service needs systemd >= 239; on older versions the unknown group
# would leave the panel with a filter it cannot start under (xs-ui.service.*).
SystemCallFilter=@system-service
SystemCallErrorNumber=EPERM
EOF
    fi
    if [[ ! -s "$temp_file" ]]; then
        rm -f "$temp_file"
        return 1
    fi
    chmod 644 "$temp_file"
    mv -f "$temp_file" "$dropin" || { rm -f "$temp_file"; return 1; }
    if command -v systemctl > /dev/null 2>&1; then
        systemctl daemon-reload > /dev/null 2>&1 || true
    fi
    return 0
}

# Lands a systemd unit file at ${xsui_service}/xs-ui.service via a temp file +
# atomic mv, so a failed cp/curl or an interrupted mv never leaves a
# truncated unit file at the live path -- systemd would then fail to parse
# it on the next daemon-reload/start. Same pattern already used for
# /usr/bin/xs-ui elsewhere in this script. source_is_url picks cp (from a
# file already extracted from the release tarball) vs curl (GitHub fallback).
_install_xsui_service_unit() {
    local source="$1"
    local source_is_url="$2"
    local dest="${xsui_service}/xs-ui.service"
    local temp_file="${dest}.tmp.$$"

    rm -f "$temp_file"
    if [[ "$source_is_url" == "true" ]]; then
        ${curl_bin} -fLRo "$temp_file" "$source" > /dev/null 2>&1
    else
        cp -f "$source" "$temp_file" > /dev/null 2>&1
    fi
    if [[ $? -ne 0 ]]; then
        rm -f "$temp_file"
        return 1
    fi
    if [[ ! -s "$temp_file" ]]; then
        rm -f "$temp_file"
        return 1
    fi
    mv -f "$temp_file" "$dest"
    if [[ $? -ne 0 ]]; then
        rm -f "$temp_file"
        return 1
    fi
    if ! _xsui_service_write_paths_dropin; then
        echo -e "${yellow}警告：无法刷新 ${xsui_service}/xs-ui.service.d/10-xsui-sandbox.conf。${plain}"
        echo -e "${yellow}若 XSUI_DB_FOLDER 或 XSUI_LOG_FOLDER 指向 /etc/xs-ui 和 /var/log/xs-ui 之外，面板在 ProtectSystem=full 下可能无法写入。${plain}"
    fi
    _xsui_warn_unsupported_hardening
    return 0
}

# Older tags predate some of these files (xs-ui.rc arrived in v2.8.4). Serving
# main's copy against an old binary is the mismatch this pinning exists to
# prevent, so probe before the old install is removed and refuse the tag.
require_repo_files() {
    local ref="$1" name status
    shift
    [[ "${ref}" == "main" ]] && return 0
    for name in "$@"; do
        status=$(${curl_bin} -sIL --retry 3 --connect-timeout 15 -o /dev/null -w '%{http_code}' "https://raw.githubusercontent.com/yangxiaobai118/xs-ui/${ref}/${name}")
        if [[ "${status}" != "200" ]]; then
            _fail "错误：${name} 在 ${ref} 中不可用（HTTP ${status}）。请更新到包含该文件的版本，或更新到 'dev-latest'。当前安装未被改动。"
        fi
    done
}

update_xs-ui() {
    cd ${xsui_folder%/xs-ui}/

    load_xsui_env

    if [ -f "${xsui_folder}/xs-ui" ]; then
        current_xsui_version=$(${xsui_folder}/xs-ui -v)
        echo -e "${green}当前 xs-ui 版本: ${current_xsui_version}${plain}"
    else
        _fail "错误：无法识别当前 xs-ui 版本"
    fi

    echo -e "${green}正在下载新版本 xs-ui...${plain}"

    # XSUI_UPDATE_TAG lets the panel target a specific release tag (e.g. the
    # rolling dev-latest pre-release). Empty keeps the default latest-stable flow.
    if [[ -n "${XSUI_UPDATE_TAG}" ]]; then
        tag_version="${XSUI_UPDATE_TAG}"
        echo -e "${green}使用更新标签: ${tag_version}${plain}"
    else
        tag_version=$(${curl_bin} -Ls "https://api.github.com/repos/yangxiaobai118/xs-ui/releases/latest" 2> /dev/null | sed -nE 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p')
        if [[ ! -n "$tag_version" ]]; then
            _fail "错误：获取 xs-ui 版本失败，可能是 GitHub API 限制所致，请稍后重试"
        fi
        if [[ ! "$tag_version" =~ ^v?[0-9]{1,6}\.[0-9]{1,6}(\.[0-9]{1,6})?([.-][0-9A-Za-z.-]+)?$ ]]; then
            _fail "错误：GitHub API 返回了异常的 xs-ui 版本号：${tag_version}"
        fi
    fi
    echo -e "已获取 xs-ui 最新版本: ${tag_version}，开始安装..."
    # xs-ui.rc and the unit files must come from the binary's own release; only the
    # rolling dev build tracks main. xs-ui.sh ships in the archive and needs no GitHub check.
    script_ref="${tag_version}"
    if [[ "${tag_version}" == "dev-latest" ]]; then
        script_ref="main"
    fi
    # The unit files are only fetched when the release tarball lacks them, so
    # they are checked at that point instead of here.
    [[ $release == "alpine" ]] && require_repo_files "${script_ref}" "xs-ui.rc"
    # Prefer a working GitHub mirror: probe a small range and pick the fastest.
    xsui_release_bases() {
        if [[ -n "${XSUI_DOWNLOAD_MIRROR:-}" ]]; then
            printf '%s\n' "${XSUI_DOWNLOAD_MIRROR%/}"
            return 0
        fi
        printf '%s\n' \
            "https://ghfast.top/https://github.com/yangxiaobai118/xs-ui/releases/download" \
            "https://gh-proxy.com/https://github.com/yangxiaobai118/xs-ui/releases/download" \
            "https://ghproxy.net/https://github.com/yangxiaobai118/xs-ui/releases/download" \
            "https://gh.llkk.cc/https://github.com/yangxiaobai118/xs-ui/releases/download" \
            "https://github.moeyy.xyz/https://github.com/yangxiaobai118/xs-ui/releases/download" \
            "https://ghproxy.cc/https://github.com/yangxiaobai118/xs-ui/releases/download" \
            "https://github.com/yangxiaobai118/xs-ui/releases/download"
    }
    xsui_probe_speed() {
        local speed
        speed=$(${curl_bin} -fsL -r 0-262143 -o /dev/null --max-time 12 --connect-timeout 8 -w '%{speed_download}' "$1" 2>/dev/null || true)
        [[ "${speed}" =~ ^[0-9]+([.][0-9]+)?$ ]] || speed=0
        printf '%s' "${speed}"
    }
    xsui_pick_release_base() {
        local tag="$1" asset="$2" base best="" best_speed=0 speed
        while IFS= read -r base; do
            speed=$(xsui_probe_speed "${base}/${tag}/${asset}")
            if awk -v s="${speed}" -v b="${best_speed}" 'BEGIN{exit !(s > b)}'; then
                best="${base}"
                best_speed="${speed}"
            fi
        done < <(xsui_release_bases)
        if [[ -z "${best}" ]]; then
            best="https://github.com/yangxiaobai118/xs-ui/releases/download"
        fi
        printf '%s' "${best}"
    }
    # Download with resume; if a source stalls, move to the next candidate.
    xsui_download_archive() {
        local tag="$1" asset="$2" dest="$3" base speed
        local -a bases=() speeds=()
        while IFS= read -r base; do
            speed=$(xsui_probe_speed "${base}/${tag}/${asset}")
            bases+=("${base}")
            speeds+=("${speed}")
        done < <(xsui_release_bases)
        local i j n=${#bases[@]} tmp
        for ((i = 0; i < n; i++)); do
            for ((j = i + 1; j < n; j++)); do
                if awk -v a="${speeds[j]}" -v b="${speeds[i]}" 'BEGIN{exit !(a > b)}'; then
                    tmp=${speeds[i]}; speeds[i]=${speeds[j]}; speeds[j]=$tmp
                    tmp=${bases[i]}; bases[i]=${bases[j]}; bases[j]=$tmp
                fi
            done
        done
        for base in "${bases[@]}"; do
            echo -e "Source: ${base}"
            if ${curl_bin} -fL -C - --retry 3 --retry-delay 3 --retry-all-errors --connect-timeout 15 --speed-limit 51200 --speed-time 20 --max-time 1800 -o "${dest}" "${base}/${tag}/${asset}"; then
                if [[ -s "${dest}" ]] && [[ "$(head -c 2 "${dest}" | od -An -tx1 | tr -d ' 
')" == "1f8b" ]]; then
                    printf '%s' "${base}" > "${dest}.base"
                    return 0
                fi
                rm -f "${dest}"
                echo -e "[33m${base} 返回的不是有效压缩包，切换到下一个源...[0m"
            fi
            echo -e "Source too slow, switching to the next one..."
        done
        return 1
    }
    local release_base
    if ! xsui_download_archive "${tag_version}" "xs-ui-linux-$(arch).tar.gz" "${xsui_folder}-linux-$(arch).tar.gz"; then
        _fail "下载失败：请检查网络，或设置 XSUI_DOWNLOAD_MIRROR"
    fi
    release_base=$(cat "${xsui_folder}-linux-$(arch).tar.gz.base")
    local archive_url="${release_base}/${tag_version}/xs-ui-linux-$(arch).tar.gz"
local archive_size
archive_size=$(${curl_bin} -fsSLI --retry 3 --connect-timeout 15 "${archive_url}" 2>/dev/null | tr -d '\r' | awk 'tolower($1)=="content-length:" {print $2}' | tail -n 1)
if [ -n "${archive_size}" ]; then
    echo -e "安装包大小: $(awk -v s="${archive_size}" 'BEGIN {printf "%.1f MB", s/1048576}')"
fi
    if [[ ! -s ${xsui_folder}-linux-$(arch).tar.gz ]]; then
        rm ${xsui_folder}-linux-$(arch).tar.gz -f > /dev/null 2>&1
        _fail "错误：下载的 xs-ui 发布压缩包为空，请确认服务器可以访问 GitHub"
    fi
    # Releases publish <asset>.sha256 next to each archive. A mismatch or a
    # failed sidecar download aborts the update; only a 404 (releases
    # predating the sidecar) is tolerated with a warning.
    archive="${xsui_folder}-linux-$(arch).tar.gz"
    rm -f "${archive}.sha256"
    archive_asset_url="${release_base}/${tag_version}/xs-ui-linux-$(arch).tar.gz"
    canonical_archive_url="${archive_asset_url}"
    if [[ "${canonical_archive_url}" == *"https://github.com/"* ]]; then
        canonical_archive_url="https://github.com/${canonical_archive_url#*https://github.com/}"
    fi
    sidecar_sources=("${canonical_archive_url}")
    [[ "${archive_asset_url}" != "${canonical_archive_url}" ]] && sidecar_sources+=("${archive_asset_url}")
    expected_sha256=""
    sidecar_missing=0
    sidecar_invalid=0
    sidecar_failed=0
    for sidecar_source in "${sidecar_sources[@]}"; do
        rm -f "${archive}.sha256"
        sidecar_code=$(${curl_bin} -sL --retry 3 --retry-delay 3 --connect-timeout 15 --max-time 60 -o "${archive}.sha256" -w '%{http_code}' "${sidecar_source}.sha256" 2> /dev/null)
        if [[ "${sidecar_code}" == "404" ]]; then
            sidecar_missing=1
            continue
        fi
        if [[ "${sidecar_code}" != "200" ]]; then
            sidecar_failed=1
            continue
        fi
        candidate_sha256=$(awk 'NR == 1 {print $1}' "${archive}.sha256" | tr -d '
')
        if [[ "${candidate_sha256}" =~ ^[0-9a-f]{64}$ ]]; then
            expected_sha256="${candidate_sha256}"
            break
        fi
        sidecar_invalid=1
        echo -e "${yellow}校验和地址返回了非校验和内容，尝试其它来源...${plain}"
    done
    if [[ -z "${expected_sha256}" ]]; then
        rm -f "${archive}.sha256"
        if [[ "${sidecar_missing}" -eq 1 && "${sidecar_invalid}" -eq 0 && "${sidecar_failed}" -eq 0 ]]; then
            echo -e "${yellow}此版本未发布校验和，跳过校验${plain}"
        else
            rm -f "${archive}"
            _fail "错误：无法获取 xs-ui-linux-$(arch).tar.gz 的有效校验和（镜像返回了网页或校验和文件损坏）"
        fi
    else
        actual_sha256=$(sha256sum "${archive}" | awk '{print $1}')
        rm -f "${archive}.sha256"
        if [[ "${expected_sha256}" != "${actual_sha256}" ]]; then
            rm -f "${archive}"
            _fail "错误：$(basename "${archive}") 的校验和不匹配：期望 ${expected_sha256}，实际 ${actual_sha256}"
        fi
        echo -e "${green}校验和已验证: ${actual_sha256}${plain}"
    fi

    # Download everything before xs-ui stops, because its Xray and any panel egress bridge
    # stop with it. Alpine's init script is the only file the archive lacks.
    if [[ $release == "alpine" ]]; then
        echo -e "${green}正在下载启动脚本 xs-ui.rc...${plain}"
        xsui_rc_temp="/etc/init.d/xs-ui.tmp.$$"
        rm -f "${xsui_rc_temp}"
        ${curl_bin} -fLRo "${xsui_rc_temp}" "https://raw.githubusercontent.com/yangxiaobai118/xs-ui/${script_ref}/xs-ui.rc" > /dev/null 2>&1
        if [[ $? -ne 0 ]]; then
            rm -f "${xsui_rc_temp}" "${archive}"
            _fail "错误：下载启动脚本 xs-ui.rc 失败，请确认服务器可以访问 GitHub"
        fi
        if [[ ! -s "${xsui_rc_temp}" ]]; then
            rm -f "${xsui_rc_temp}" "${archive}"
            _fail "错误：下载的启动脚本 xs-ui.rc 为空，请确认服务器可以访问 GitHub"
        fi
    fi

    # Unpack and validate the release before stopping or removing the live
    # installation, so an archive that is unreadable cannot leave the panel down.
    local update_stage="${xsui_folder}-update-stage.$$"
    rm -rf "${update_stage}"
    mkdir -p "${update_stage}" || _fail "错误：无法创建更新暂存目录"
    if ! tar -xzf "${archive}" -C "${update_stage}" > /dev/null 2>&1 || [[ ! -s "${update_stage}/xs-ui/xs-ui" ]]; then
        rm -rf "${update_stage}" "${archive}"
        _fail "错误：解压 xs-ui 发布压缩包失败，当前安装未作修改"
    fi

    if [[ -e ${xsui_folder}/ ]]; then
        echo -e "${green}正在停止 xs-ui...${plain}"
        if [[ $release == "alpine" ]]; then
            if [ -f "/etc/init.d/xs-ui" ]; then
                rc-service xs-ui stop > /dev/null 2>&1
                rc-update del xs-ui > /dev/null 2>&1
                echo -e "${green}正在移除旧的服务单元...${plain}"
                rm -f /etc/init.d/xs-ui > /dev/null 2>&1
            else
                rm xs-ui-linux-$(arch).tar.gz -f > /dev/null 2>&1
                _fail "错误：未安装 xs-ui 服务单元。"
            fi
        else
            if [ -f "${xsui_service}/xs-ui.service" ]; then
                systemctl stop xs-ui > /dev/null 2>&1
                systemctl disable xs-ui > /dev/null 2>&1
                echo -e "${green}正在移除旧的 systemd 单元...${plain}"
                rm ${xsui_service}/xs-ui.service -f > /dev/null 2>&1
                systemctl daemon-reload > /dev/null 2>&1
            else
                rm xs-ui-linux-$(arch).tar.gz -f > /dev/null 2>&1
                _fail "错误：未安装 xs-ui systemd 单元。"
            fi
        fi
        # Kill any leftover mtg (MTProto) sidecars. xs-ui runs them outside its own
        # lifecycle, so on Linux a stale one can survive the stop and keep holding
        # an inbound port with an outdated secret, silently breaking new clients.
        # The new panel respawns a clean mtg per inbound on next start.
        pkill -f 'mtg-linux-[^ ]* run ' > /dev/null 2>&1 || true
        pkill -f 'tuic-server.*-c .*bin/tuic/tuic_[0-9]+\.json' > /dev/null 2>&1 || true
        echo -e "${green}正在移除旧的 xs-ui 版本...${plain}"
        rm ${xsui_folder} -f > /dev/null 2>&1
        rm ${xsui_folder}/xs-ui.service -f > /dev/null 2>&1
        rm ${xsui_folder}/xs-ui.service.debian -f > /dev/null 2>&1
        rm ${xsui_folder}/xs-ui.service.arch -f > /dev/null 2>&1
        rm ${xsui_folder}/xs-ui.service.rhel -f > /dev/null 2>&1
        rm ${xsui_folder}/xs-ui -f > /dev/null 2>&1
        rm ${xsui_folder}/xs-ui.sh -f > /dev/null 2>&1
        echo -e "${green}正在移除旧的 mtg 版本...${plain}"
        rm ${xsui_folder}/bin/mtg-linux-$(arch) -f > /dev/null 2>&1
        echo -e "${green}正在移除旧的 xray 版本...${plain}"
        rm ${xsui_folder}/bin/xray-linux-$(arch) -f > /dev/null 2>&1
        echo -e "${green}正在移除旧的 README 和 LICENSE 文件...${plain}"
        rm ${xsui_folder}/bin/README.md -f > /dev/null 2>&1
        rm ${xsui_folder}/bin/LICENSE -f > /dev/null 2>&1
        rm ${xsui_folder}/bin/tuic-server -f > /dev/null 2>&1
        rm ${xsui_folder}/bin/tuic -rf > /dev/null 2>&1
    else
        rm xs-ui-linux-$(arch).tar.gz -f > /dev/null 2>&1
        _fail "错误：未安装 xs-ui。"
    fi

    echo -e "${green}正在安装新版本 xs-ui...${plain}"
    rm -f "${archive}" > /dev/null 2>&1
    if [[ ! -s "${update_stage}/xs-ui/xs-ui" ]] || ! cp -a "${update_stage}/xs-ui/." "${xsui_folder}/"; then
        rm -rf "${update_stage}"
        _fail "错误：无法把已校验的新版本放入安装目录"
    fi
    rm -rf "${update_stage}"
    cd xs-ui > /dev/null 2>&1
    if [[ $? -ne 0 || ! -s xs-ui ]]; then
        _fail "错误：新版本中缺少 xs-ui 二进制文件"
    fi
    chmod +x xs-ui > /dev/null 2>&1

    # Check the system's architecture and rename the file accordingly.
    # The panel binary maps GOARCH=arm to "arm32" (internal/xray/process.go),
    # so the Xray binary must be named xray-linux-arm32; mtg keeps plain "arm".
    if [[ $(arch) == "armv5" || $(arch) == "armv6" || $(arch) == "armv7" ]]; then
        mv bin/xray-linux-$(arch) bin/xray-linux-arm32 > /dev/null 2>&1
        chmod +x bin/xray-linux-arm32 > /dev/null 2>&1
        if [[ -f bin/mtg-linux-$(arch) ]]; then
            mv bin/mtg-linux-$(arch) bin/mtg-linux-arm > /dev/null 2>&1
            chmod +x bin/mtg-linux-arm > /dev/null 2>&1
        fi
    fi

    chmod +x xs-ui bin/xray-linux-$(arch) > /dev/null 2>&1
    if [[ -f bin/mtg-linux-arm ]]; then
        chmod +x bin/mtg-linux-arm > /dev/null 2>&1
    elif [[ -f bin/mtg-linux-$(arch) ]]; then
        chmod +x bin/mtg-linux-$(arch) > /dev/null 2>&1
    fi

    # The archive's xs-ui.sh is built from the same commit as the binary.
    echo -e "${green}正在安装 xs-ui.sh 脚本...${plain}"
    local xsui_script_temp="/usr/bin/xs-ui-temp.$$"
    if ! cp -f xs-ui.sh "${xsui_script_temp}" || ! mv -f "${xsui_script_temp}" /usr/bin/xs-ui; then
        rm -f "${xsui_script_temp}"
        _fail "错误：安装 xs-ui.sh 脚本失败"
    fi

    chmod +x ${xsui_folder}/xs-ui.sh > /dev/null 2>&1
    chmod +x /usr/bin/xs-ui > /dev/null 2>&1
    mkdir -p /var/log/xs-ui > /dev/null 2>&1

    echo -e "${green}正在修改所有者...${plain}"
    chown -R root:root ${xsui_folder} > /dev/null 2>&1

    if [ -f "${xsui_folder}/bin/config.json" ]; then
        echo -e "${green}正在修改配置文件权限...${plain}"
        chmod 640 ${xsui_folder}/bin/config.json > /dev/null 2>&1
    fi

    # Finish the schema/data migrations before the service starts, so the service and
    # config_after_update's CLI calls never run them on the same database at once (#6728).
    echo -e "${green}正在迁移数据库...${plain}"
    "${xsui_folder}/xs-ui" migrate
    setup_fail2ban

    if [[ $release == "alpine" ]]; then
        echo -e "${green}正在安装启动脚本 xs-ui.rc...${plain}"
        mv -f "${xsui_rc_temp}" /etc/init.d/xs-ui
        if [[ $? -ne 0 ]]; then
            rm -f "${xsui_rc_temp}"
            _fail "错误：安装启动脚本 xs-ui.rc 失败"
        fi
        chmod +x /etc/init.d/xs-ui > /dev/null 2>&1
        chown root:root /etc/init.d/xs-ui > /dev/null 2>&1
        rc-update add xs-ui > /dev/null 2>&1
        rc-service xs-ui start > /dev/null 2>&1
    else
        if [ -f "xs-ui.service" ]; then
            echo -e "${green}正在安装 systemd 单元...${plain}"
            if ! _install_xsui_service_unit "xs-ui.service" "false"; then
                echo -e "${red}复制 xs-ui.service 失败${plain}"
                exit 1
            fi
        else
            service_installed=false
            case "${release}" in
                ubuntu | debian | armbian)
                    if [ -f "xs-ui.service.debian" ]; then
                        echo -e "${green}正在安装 debian 系 systemd 单元...${plain}"
                        if _install_xsui_service_unit "xs-ui.service.debian" "false"; then
                            service_installed=true
                        fi
                    fi
                    ;;
                arch | manjaro | parch)
                    if [ -f "xs-ui.service.arch" ]; then
                        echo -e "${green}正在安装 arch 系 systemd 单元...${plain}"
                        if _install_xsui_service_unit "xs-ui.service.arch" "false"; then
                            service_installed=true
                        fi
                    fi
                    ;;
                *)
                    if [ -f "xs-ui.service.rhel" ]; then
                        echo -e "${green}正在安装 rhel 系 systemd 单元...${plain}"
                        if _install_xsui_service_unit "xs-ui.service.rhel" "false"; then
                            service_installed=true
                        fi
                    fi
                    ;;
            esac

            # If service file not found in tar.gz, download from GitHub
            if [ "$service_installed" = false ]; then
                echo -e "${yellow}压缩包中未找到服务文件，正在从 GitHub 下载...${plain}"
                case "${release}" in
                    ubuntu | debian | armbian)
                        service_unit_url="https://raw.githubusercontent.com/yangxiaobai118/xs-ui/${script_ref}/xs-ui.service.debian"
                        ;;
                    arch | manjaro | parch)
                        service_unit_url="https://raw.githubusercontent.com/yangxiaobai118/xs-ui/${script_ref}/xs-ui.service.arch"
                        ;;
                    *)
                        service_unit_url="https://raw.githubusercontent.com/yangxiaobai118/xs-ui/${script_ref}/xs-ui.service.rhel"
                        ;;
                esac

                if ! _install_xsui_service_unit "$service_unit_url" "true"; then
                    echo -e "${red}无法从 GitHub (${script_ref}) 安装 xs-ui.service — 发布压缩包中也未附带${plain}"
                    exit 1
                fi
            fi
        fi
        chown root:root ${xsui_service}/xs-ui.service > /dev/null 2>&1
        chmod 644 ${xsui_service}/xs-ui.service > /dev/null 2>&1
        systemctl daemon-reload > /dev/null 2>&1
        systemctl enable xs-ui > /dev/null 2>&1
        systemctl start xs-ui > /dev/null 2>&1
    fi

    ensure_nginx
    ensure_singbox

    config_after_update

    echo -e "${green}xs-ui ${tag_version}${plain} 更新完成，面板正在运行..."
    echo -e ""
    echo -e "┌───────────────────────────────────────────────────────┐
│  ${blue}xs-ui 控制菜单用法（子命令）:${plain}                         │
│                                                       │
│  ${blue}xs-ui${plain}              - 管理脚本                         │
│  ${blue}xs-ui start${plain}        - 启动                             │
│  ${blue}xs-ui stop${plain}         - 停止                             │
│  ${blue}xs-ui restart${plain}      - 重启                             │
│  ${blue}xs-ui status${plain}       - 当前状态                         │
│  ${blue}xs-ui settings${plain}     - 当前设置                         │
│  ${blue}xs-ui enable${plain}       - 启用开机自启                     │
│  ${blue}xs-ui disable${plain}      - 禁用开机自启                     │
│  ${blue}xs-ui log${plain}          - 查看日志                         │
│  ${blue}xs-ui banlog${plain}       - 查看 Fail2ban 封禁日志           │
│  ${blue}xs-ui update${plain}       - 更新                             │
│  ${blue}xs-ui legacy${plain}       - 旧版本                           │
│  ${blue}xs-ui install${plain}      - 安装                             │
│  ${blue}xs-ui uninstall${plain}    - 卸载                             │
└───────────────────────────────────────────────────────┘"
}

nginx_ready() {
    command -v nginx > /dev/null 2>&1 && return 0
    [ -n "${xsui_folder:-}" ] && [ -x "${xsui_folder}/bin/nginx" ] && return 0
    [ -x /usr/local/xs-ui/bin/nginx ] && return 0
    return 1
}

ensure_nginx() {
    if nginx_ready; then
        echo -e "${green}nginx 已安装，检查运行状态...${plain}"
    else
        echo -e "${yellow}未检测到 nginx，正在安装...${plain}"
        if command -v apt-get > /dev/null 2>&1; then
            apt-get update -qq > /dev/null 2>&1
            DEBIAN_FRONTEND=noninteractive apt-get install -y nginx > /dev/null 2>&1
        elif command -v dnf > /dev/null 2>&1; then
            dnf install -y nginx > /dev/null 2>&1
        elif command -v yum > /dev/null 2>&1; then
            yum install -y nginx > /dev/null 2>&1
        elif command -v apk > /dev/null 2>&1; then
            apk add --no-cache nginx > /dev/null 2>&1
        elif command -v zypper > /dev/null 2>&1; then
            zypper -q install -y nginx > /dev/null 2>&1
        else
            echo -e "${red}没有可用的包管理器，nginx 安装失败${plain}"
            return 1
        fi
    fi
    if command -v systemctl > /dev/null 2>&1; then
        systemctl enable nginx > /dev/null 2>&1 || true
        systemctl start nginx > /dev/null 2>&1 || systemctl restart nginx > /dev/null 2>&1 || true
    elif command -v rc-service > /dev/null 2>&1; then
        rc-service nginx start > /dev/null 2>&1 || rc-service nginx restart > /dev/null 2>&1 || true
    fi
    if nginx_ready; then
        echo -e "${green}nginx 已启动${plain}"
    fi
}

ensure_singbox() {
    local bin="${xsui_folder}/bin/sing-box"
    if [[ -x "$bin" ]]; then
        echo -e "${green}sing-box 已安装，随面板启动${plain}"
    else
        local arch
        case "$(uname -m)" in
            x86_64 | amd64) arch="amd64" ;;
            aarch64 | arm64) arch="arm64" ;;
            armv7l | armv7) arch="armv7" ;;
            armv6l | armv6) arch="armv6" ;;
            i386 | i686) arch="386" ;;
            s390x) arch="s390x" ;;
            *) arch="amd64" ;;
        esac
        local url="https://github.com/yangxiaobai118/xs-ui/releases/download/v${tag_version}/sing-box-linux-${arch}.tar.gz"
        echo -e "${yellow}未检测到 sing-box，正在下载 ${arch} 版本...${plain}"
        if curl -fL "$url" -o /tmp/sing-box-update.tar.gz > /dev/null 2>&1; then
            tar -xzf /tmp/sing-box-update.tar.gz -C "${xsui_folder}/bin" sing-box sing-box.version > /dev/null 2>&1 || true
            chmod +x "${xsui_folder}/bin/sing-box" > /dev/null 2>&1 || true
            rm -f /tmp/sing-box-update.tar.gz
            if [[ -x "$bin" ]]; then
                echo -e "${green}sing-box 已安装${plain}"
                systemctl restart xs-ui > /dev/null 2>&1 || rc-service xs-ui restart > /dev/null 2>&1 || true
            else
                echo -e "${red}sing-box 解压失败${plain}"
            fi
        else
            echo -e "${red}sing-box 下载失败：${url}${plain}"
        fi
    fi
}

echo -e "${green}正在运行...${plain}"
if [[ "${XSUI_IN_DOCKER:-}" == "true" ]]; then
    _fail "ERROR: This panel runs from a container image and cannot be updated in place. Update the image and recreate the container on the host with 'docker compose pull && docker compose up -d', or 'git pull && docker compose up -d --build' if you build it from the repository."
fi
require_writable_update_paths
install_base
update_xs-ui $1

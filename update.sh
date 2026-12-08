#!/bin/bash
# update.sh [vX.Y.Z] updates Space UI to a release, the latest when none is
# given. Every way to update runs it: the panel's button, `space-ui update`
# and the menu run the copy in the panel's folder, which came with the
# installed release. It works in two steps:
#
#  prepare  (this copy) downloads the release archive, checks its SHA-256
#           against the one GitHub publishes, unpacks it beside the panel
#           and checks that the new binary runs here. The panel keeps
#           running; a failure leaves everything as it was.
#  apply    (the copy from the new archive, update.sh --apply) stops the
#           panel, backs up the database, puts the new files in place,
#           migrates, starts the panel and checks that it, and Xray if it
#           ran, stay up. On any failure it puts the previous version, menu,
#           service unit and database back and starts them again.
#
# The output goes to update.log in the log folder as well; update.result
# there holds the outcome the panel shows: "ok vX.Y.Z" or "failed: why";
# after a failure the panel runs the version it ran before.
#
# One update runs at a time: both steps hold update_lock. Holding it, an
# update first tidies up after one a crash or a reboot cut short.

red='\033[0;31m'
green='\033[0;32m'
yellow='\033[0;33m'
plain='\033[0m'

space_ui_folder="${SPACE_UI_MAIN_FOLDER:=/usr/local/space-ui}"
space_ui_service="${SPACE_UI_SERVICE:=/etc/systemd/system}"
db_folder="${SPACE_UI_DB_FOLDER:=/etc/space-ui}"
log_folder="${SPACE_UI_LOG_FOLDER:=/var/log/space-ui}"
update_log="${log_folder}/update.log"
update_result="${log_folder}/update.result"
repo="disp911/space-ui"
releases_api="https://api.github.com/repos/${repo}/releases"
backups_kept=3
# The menu (space-ui.sh) takes the same lock.
update_lock=/run/space-ui-update.lock

say() { echo -e "${green}$*${plain}"; }
warn() { echo -e "${yellow}$*${plain}"; }

# result records the outcome for the panel in one write.
result() {
    printf '%s\n' "$1" > "${update_result}.tmp" && mv -f "${update_result}.tmp" "$update_result"
}

# fail ends an update that has not changed anything yet.
fail() {
    echo -e "${red}$*${plain}"
    result "failed: $*"
    exit 1
}

if [[ $EUID -ne 0 ]]; then
    echo -e "${red}Run this script as root.${plain}"
    exit 1
fi

if [[ -f /etc/os-release ]]; then
    source /etc/os-release
elif [[ -f /usr/lib/os-release ]]; then
    source /usr/lib/os-release
else
    echo -e "${red}Cannot tell the operating system.${plain}"
    exit 1
fi
release=$ID

arch() {
    case "$(uname -m)" in
        x86_64 | x64 | amd64) echo 'amd64' ;;
        i*86 | x86) echo '386' ;;
        armv8* | armv8 | arm64 | aarch64) echo 'arm64' ;;
        armv7* | armv7 | arm) echo 'armv7' ;;
        armv6* | armv6) echo 'armv6' ;;
        armv5* | armv5) echo 'armv5' ;;
        s390x) echo 's390x' ;;
        *) echo 'unsupported' ;;
    esac
}

# fetch runs curl, over IPv4 when the default way fails; it fails on any
# HTTP error.
fetch() {
    curl -fLsS "$@" || curl -4fLsS "$@"
}

install_base() {
    say "Installing dependency packages..."
    case "${release}" in
        ubuntu | debian | armbian)
            apt-get update > /dev/null 2>&1 && apt-get install -y -q curl tar tzdata openssl > /dev/null 2>&1
            ;;
        fedora | amzn | virtuozzo | rhel | almalinux | rocky | ol)
            dnf install -y -q curl tar tzdata openssl > /dev/null 2>&1
            ;;
        centos)
            if [[ "${VERSION_ID}" =~ ^7 ]]; then
                yum install -y -q curl tar tzdata openssl > /dev/null 2>&1
            else
                dnf install -y -q curl tar tzdata openssl > /dev/null 2>&1
            fi
            ;;
        arch | manjaro | parch)
            pacman -S --needed --noconfirm curl tar tzdata openssl > /dev/null 2>&1
            ;;
        opensuse-tumbleweed | opensuse-leap)
            zypper refresh > /dev/null 2>&1 && zypper -q install -y curl tar timezone openssl > /dev/null 2>&1
            ;;
        alpine)
            apk update > /dev/null 2>&1 && apk add curl tar tzdata openssl > /dev/null 2>&1
            ;;
        *)
            apt-get update > /dev/null 2>&1 && apt install -y -q curl tar tzdata openssl > /dev/null 2>&1
            ;;
    esac
}

# tag_of prints the tag_name of a release's JSON.
tag_of() {
    grep -o '"tag_name": *"[^"]*"' <<< "$1" | head -n 1 | sed 's/.*"\([^"]*\)"$/\1/'
}

# asset_digest prints the SHA-256 GitHub publishes for the named asset of a
# release's JSON: the first digest after the asset's name.
asset_digest() {
    tr -d '\n' <<< "$1" | tr ',' '\n' | awk -v name="\"$2\"" '
        index($0, "\"name\"") && index($0, name) { found = 1; next }
        found && index($0, "\"digest\"") {
            if (match($0, /sha256:[0-9a-f]+/)) print substr($0, RSTART + 7, RLENGTH - 7)
            exit
        }'
}

# ---- prepare ----------------------------------------------------------------

prepare() {
    local tag="$1" json asset digest current staging

    [[ "$(arch)" == unsupported ]] && fail "Unsupported CPU architecture: $(uname -m)"
    [[ -x "${space_ui_folder}/space-ui" ]] || fail "Space UI is not installed in ${space_ui_folder}: install it with install.sh"
    current=$("${space_ui_folder}/space-ui" -v)

    # Run from a pipe (curl | bash) the script itself is stdin: nothing may read it.
    install_base < /dev/null

    if [[ -z "$tag" ]]; then
        json=$(fetch "${releases_api}/latest") || fail "Cannot reach GitHub to learn the latest release"
        tag=$(tag_of "$json")
    fi
    [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "Not a release: ${tag:-none}"
    json=$(fetch "${releases_api}/tags/${tag}") || fail "Cannot get release ${tag} from GitHub"
    asset="space-ui-linux-$(arch).tar.gz"
    digest=$(asset_digest "$json" "$asset")
    [[ ${#digest} -eq 64 ]] || fail "GitHub publishes no SHA-256 for ${asset} of ${tag}"

    say "Updating Space UI v${current} to ${tag}"
    staging=$(mktemp -d "${space_ui_folder}.new.XXXXXX") || fail "Cannot make a folder beside ${space_ui_folder}"
    trap 'rm -rf "$staging"' EXIT

    say "Downloading ${asset}..."
    fetch -o "${staging}/${asset}" "https://github.com/${repo}/releases/download/${tag}/${asset}" || fail "Cannot download ${asset} of ${tag}"
    echo "${digest}  ${staging}/${asset}" | sha256sum -c - > /dev/null 2>&1 || fail "${asset} does not match the SHA-256 GitHub publishes for it"
    tar -xzf "${staging}/${asset}" -C "$staging" || fail "Cannot unpack ${asset}"
    rm -f "${staging}/${asset}"
    for f in space-ui update.sh space-ui.sh; do
        [[ -f "${staging}/space-ui/${f}" ]] || fail "${asset} of ${tag} has no ${f}"
    done
    chmod +x "${staging}/space-ui/space-ui"
    [[ "$("${staging}/space-ui/space-ui" -v 2> /dev/null)" == "${tag#v}" ]] || fail "The space-ui of ${tag} does not run on this server"

    # The new release's own update.sh puts it in place.
    trap - EXIT
    exec bash "${staging}/space-ui/update.sh" --apply "$tag" "$staging" < /dev/null
}

# ---- apply ------------------------------------------------------------------

alpine() { [[ $release == alpine ]]; }

unit_file() {
    if alpine; then echo /etc/init.d/space-ui; else echo "${space_ui_service}/space-ui.service"; fi
}

svc_stop() {
    if alpine; then rc-service space-ui stop > /dev/null 2>&1; else systemctl stop space-ui > /dev/null 2>&1; fi
}

# The panel must not inherit the update lock (fd 9) and hold it for good.
svc_start() {
    if alpine; then
        rc-update add space-ui > /dev/null 2>&1
        rc-service space-ui start > /dev/null 2>&1 9>&-
    else
        systemctl daemon-reload > /dev/null 2>&1
        systemctl enable space-ui > /dev/null 2>&1
        systemctl start space-ui > /dev/null 2>&1 9>&-
    fi
}

# recover tidies up after an update a crash or a reboot cut short. Between
# moving the old version aside and the new one in there is no panel folder:
# then the old version comes back. The folders such updates left beside the
# panel go. Holding the lock, no running update is using them.
recover() {
    local left
    if [[ ! -e "$space_ui_folder" ]]; then
        for left in "${space_ui_folder}".new.*/old; do
            [[ -x "${left}/space-ui" ]] || continue
            warn "An update was cut short; the version it put aside is back."
            mv "$left" "$space_ui_folder" && break
        done
    fi
    rm -rf "${space_ui_folder}".new.*
}

svc_active() {
    if alpine; then rc-service space-ui status > /dev/null 2>&1; else systemctl is-active --quiet space-ui; fi
}

# svc_restarts counts the restarts systemd made after a failure.
svc_restarts() {
    if alpine; then echo 0; else systemctl show -p NRestarts --value space-ui 2> /dev/null || echo 0; fi
}

xray_running() {
    pgrep -f "${space_ui_folder}/bin/xray-linux" > /dev/null 2>&1
}

# install_unit puts the service unit of the release in the panel's folder in
# place.
install_unit() {
    local src
    if alpine; then
        src=space-ui.rc
    else
        case "${release}" in
            ubuntu | debian | armbian) src=space-ui.service.debian ;;
            arch | manjaro | parch) src=space-ui.service.arch ;;
            *) src=space-ui.service.rhel ;;
        esac
    fi
    cp -f "${space_ui_folder}/${src}" "$(unit_file)" || return 1
    chown root:root "$(unit_file)"
    if alpine; then chmod +x "$(unit_file)"; else chmod 644 "$(unit_file)"; fi
}

# put_menu installs the menu under a new inode: the menu may be the very
# script running this update, and bash reads it as it goes.
put_menu() {
    cp -f "$1" /usr/bin/space-ui.new && chmod +x /usr/bin/space-ui.new && mv -f /usr/bin/space-ui.new /usr/bin/space-ui
}

gen_random_string() {
    openssl rand -base64 $(($1 * 2)) | tr -dc 'a-zA-Z0-9' | head -c "$1"
}

# panel_comes_up waits up to 30 seconds for the panel to run 10 seconds in a
# row without a restart, and for Xray when it ran before the update.
panel_comes_up() {
    local xray_was="$1" restarts stable=0 i
    restarts=$(svc_restarts)
    for ((i = 0; i < 30; i++)); do
        sleep 1
        if svc_active; then stable=$((stable + 1)); else stable=0; fi
        [[ $(svc_restarts) -gt $restarts ]] && return 1
        if ((stable >= 10)) && { [[ $xray_was == 0 ]] || xray_running; }; then
            return 0
        fi
    done
    return 1
}

apply() {
    local tag="$1" staging="$2"
    local new="$2/space-ui" old="$2/old" saved="$2/saved"
    local db="${db_folder}/space-ui.db" db_backup current xray_was=0 base_path

    current=$("${space_ui_folder}/space-ui" -v)

    # rollback puts back what the update changed so far and starts the
    # previous version again.
    rollback() {
        echo -e "${red}$1${plain}"
        warn "Putting v${current} back..."
        svc_stop
        if [[ -d "$old" ]]; then
            rm -rf "$space_ui_folder"
            mv "$old" "$space_ui_folder"
        fi
        [[ -f "${saved}/menu" ]] && put_menu "${saved}/menu"
        [[ -f "${saved}/unit" ]] && cp -f "${saved}/unit" "$(unit_file)"
        if [[ -n "$db_backup" ]]; then
            rm -f "$db" "${db}-wal" "${db}-shm"
            for s in "" -wal -shm; do
                [[ -f "${db_backup}${s}" ]] && cp -a "${db_backup}${s}" "${db}${s}"
            done
        fi
        svc_start
        rm -rf "$staging"
        warn "v${current} runs again."
        result "failed: $1"
        exit 1
    }

    if [[ $(arch) == armv5 || $(arch) == armv6 || $(arch) == armv7 ]]; then
        mv "${new}/bin/xray-linux-$(arch)" "${new}/bin/xray-linux-arm"
    fi
    chmod +x "${new}/space-ui" "${new}"/bin/xray-linux-* > /dev/null 2>&1
    chmod +x "${new}"/bin/telemt-linux-* > /dev/null 2>&1

    xray_running && xray_was=1
    say "Stopping the panel..."
    svc_stop

    say "Backing up the database..."
    mkdir -p "${db_folder}/backups" "$saved" || rollback "Cannot make ${db_folder}/backups"
    if [[ -f "$db" ]]; then
        db_backup="${db_folder}/backups/space-ui-v${current}-$(date +%Y%m%d-%H%M%S).db"
        for s in "" -wal -shm; do
            if [[ -f "${db}${s}" ]]; then
                cp -a "${db}${s}" "${db_backup}${s}" || rollback "Cannot back up the database"
            fi
        done
    fi
    cp -a /usr/bin/space-ui "${saved}/menu" 2> /dev/null
    cp -a "$(unit_file)" "${saved}/unit" 2> /dev/null

    say "Putting ${tag} in place..."
    # What the panel keeps in its folder and the release does not ship,
    # such as geo files of its own and Xray's config, moves along; the
    # release's own files win.
    rm -f "${space_ui_folder}/site.sock"
    cp -an "${space_ui_folder}/." "${new}/" || rollback "Cannot carry the panel's own files over"
    chown -R root:root "$new"
    [[ -f "${new}/bin/config.json" ]] && chmod 640 "${new}/bin/config.json"
    mv "$space_ui_folder" "$old" || rollback "Cannot move v${current} aside"
    mv "$new" "$space_ui_folder" || rollback "Cannot move ${tag} in place"

    put_menu "${space_ui_folder}/space-ui.sh" || rollback "Cannot install the menu"
    mkdir -p "$log_folder"

    say "Migrating the database..."
    "${space_ui_folder}/space-ui" migrate || rollback "The database migration failed"
    base_path=$("${space_ui_folder}/space-ui" setting -show true | grep -Eo 'webBasePath: .+' | awk '{print $2}' | sed 's#^/##')
    if [[ ${#base_path} -lt 4 ]]; then
        warn "The panel's path is missing or too short, a new one is set."
        "${space_ui_folder}/space-ui" setting -webBasePath "$(gen_random_string 18)" > /dev/null
    fi

    install_unit || rollback "Cannot install the service unit"
    say "Starting the panel..."
    svc_start
    panel_comes_up "$xray_was" || rollback "${tag} did not stay up"

    rm -rf "$staging"
    # Keep the newest backups only.
    ls -1t "${db_folder}"/backups/space-ui-v*.db 2> /dev/null | tail -n +$((backups_kept + 1)) | while read -r f; do
        rm -f "$f" "${f}-wal" "${f}-shm"
    done
    say "Space UI ${tag} is running."
    result "ok ${tag}"
}

if [[ "$1" == "--apply" ]]; then
    apply "$2" "$3"
else
    # The lock outlives prepare: exec hands fd 9 on to the apply step.
    exec 9> "$update_lock"
    if ! flock -n 9; then
        echo -e "${red}Another update is running; its output is in ${update_log}.${plain}"
        exit 1
    fi
    mkdir -p "$log_folder"
    rm -f "$update_result"
    exec > >(tee "$update_log" 9>&-) 2>&1
    recover
    prepare "$1"
fi

#!/usr/bin/env bash
# Installs REAPER from a locally downloaded upstream tarball to a writable
# system prefix (/opt, or /var/opt on immutable systems where /opt is
# read-only) and publishes integration files to a writable local prefix
# (/usr/local, or /var/usrlocal).
set -euo pipefail

if [[ $# -ne 1 ]]; then
    echo "Usage: $0 <reaper-linux.tar.xz>" >&2
    exit 1
fi

local_archive="$1"
if [[ ! -f "${local_archive}" ]]; then
    echo "Local REAPER archive not found: ${local_archive}" >&2
    exit 1
fi

workdir="$(mktemp -d)"
REAPER_ARCHIVE="${workdir}/$(basename "${local_archive}")"
REAPER_EXTRACT_ROOT="${workdir}/extract"
FALLBACK_ICON_NAME="reaper"
REAPER_VST_PATH="/usr/lib64/vst;/usr/lib64/vst3;/usr/local/lib64/vst;/usr/local/lib64/vst3;~/.vst;~/.vst3"
REAPER_LV2_PATH="/usr/lib64/lv2;/usr/local/lib64/lv2;~/.lv2"
REAPER_CLAP_PATH="/usr/lib64/clap;/usr/local/lib64/clap;~/.clap;%CLAP_PATH%"

resolve_bundled_reaper_icon() {
    local script_dir=""
    local candidates=()

    script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

    if [[ -n "${CARACAL_INSTALLER_REAPER_ICON:-}" ]]; then
        candidates+=("${CARACAL_INSTALLER_REAPER_ICON}")
    fi

    candidates+=(
        "/usr/share/caracal-software-installer/assets/images/reaper.png"
        "${script_dir}/../assets/images/reaper.png"
    )

    for candidate in "${candidates[@]}"; do
        if [[ -f "${candidate}" ]]; then
            printf '%s\n' "${candidate}"
            return
        fi
    done
}

set_reaper_ini_value() {
    local ini_file="$1"
    local key="$2"
    local value="$3"

    if grep -q "^${key}=" "${ini_file}"; then
        sed -i "s|^${key}=.*|${key}=${value}|" "${ini_file}"
    else
        printf '%s=%s\n' "${key}" "${value}" >> "${ini_file}"
    fi
}

target_user_from_env() {
    local target_user="${CARACAL_INSTALLER_TARGET_USER:-${SUDO_USER:-}}"

    if [[ -z "${target_user}" || "${target_user}" == "root" ]]; then
        return 1
    fi

    printf '%s\n' "${target_user}"
}

can_write_dir() {
    local dir="$1"
    local probe=""

    mkdir -p "${dir}" 2>/dev/null || return 1
    probe="${dir}/.caracal-write-test.$$"
    if ! ( : > "${probe}" ) 2>/dev/null; then
        return 1
    fi
    rm -f -- "${probe}"
    return 0
}

resolve_install_paths() {
    if can_write_dir "/opt"; then
        SYSTEM_PREFIX="/opt"
    elif can_write_dir "/var/opt"; then
        SYSTEM_PREFIX="/var/opt"
    else
        echo "Could not find a writable system install prefix (/opt or /var/opt)." >&2
        exit 1
    fi

    if can_write_dir "/usr/local"; then
        LOCAL_PREFIX="/usr/local"
    elif can_write_dir "/var/usrlocal"; then
        LOCAL_PREFIX="/var/usrlocal"
    else
        echo "Could not find a writable local integration prefix (/usr/local or /var/usrlocal)." >&2
        exit 1
    fi

    REAPER_INSTALL_DIR="${SYSTEM_PREFIX}/REAPER"
    DESKTOP_TARGET="${LOCAL_PREFIX}/share/applications/cockos-reaper.desktop"
    ICON_THEME_DIR="${LOCAL_PREFIX}/share/icons/hicolor/256x256/apps"
    ICON_TARGET_DIR="${LOCAL_PREFIX}/share/pixmaps"
    ICON_TARGET="${ICON_THEME_DIR}/cockos-reaper.png"
    ICON_COMPAT_TARGET="${ICON_THEME_DIR}/reaper.png"
    ICON_PIXMAP_TARGET="${ICON_TARGET_DIR}/reaper.png"
}

install_user_desktop_entry() {
    local target_user=""
    local target_group=""
    local target_home=""
    local user_apps_dir=""
    local user_icon_dir=""

    if [[ "${LOCAL_PREFIX}" == "/usr/local" ]]; then
        return 0
    fi

    target_user="$(target_user_from_env || true)"
    if [[ -z "${target_user}" ]]; then
        echo "Skipping per-user REAPER desktop entry because no target desktop user is set."
        return 0
    fi

    target_home="$(getent passwd "${target_user}" | cut -d: -f6)"
    if [[ -z "${target_home}" || ! -d "${target_home}" ]]; then
        echo "Could not resolve home directory for ${target_user}; skipping per-user REAPER desktop entry."
        return 0
    fi

    target_group="$(id -gn "${target_user}" 2>/dev/null || true)"
    if [[ -z "${target_group}" ]]; then
        target_group="${target_user}"
    fi

    user_apps_dir="${target_home}/.local/share/applications"
    user_icon_dir="${target_home}/.local/share/icons/hicolor/256x256/apps"

    install -d -m755 -o "${target_user}" -g "${target_group}" "${target_home}/.local"
    install -d -m755 -o "${target_user}" -g "${target_group}" "${target_home}/.local/share"
    install -d -m755 -o "${target_user}" -g "${target_group}" "${user_apps_dir}"
    install -d -m755 -o "${target_user}" -g "${target_group}" "${target_home}/.local/share/icons"
    install -d -m755 -o "${target_user}" -g "${target_group}" "${target_home}/.local/share/icons/hicolor"
    install -d -m755 -o "${target_user}" -g "${target_group}" "${user_icon_dir}"
    install -m644 -o "${target_user}" -g "${target_group}" "${DESKTOP_TARGET}" "${user_apps_dir}/cockos-reaper.desktop"

    if [[ -f "${ICON_TARGET}" ]]; then
        install -m644 -o "${target_user}" -g "${target_group}" "${ICON_TARGET}" "${user_icon_dir}/cockos-reaper.png"
        install -m644 -o "${target_user}" -g "${target_group}" "${ICON_TARGET}" "${user_icon_dir}/reaper.png"
    fi

    if command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "${user_apps_dir}" >/dev/null 2>&1 || true
        if [[ -f "${user_apps_dir}/mimeinfo.cache" ]]; then
            chown "${target_user}:${target_group}" "${user_apps_dir}/mimeinfo.cache" 2>/dev/null || true
        fi
    fi

    if command -v gtk-update-icon-cache >/dev/null 2>&1; then
        gtk-update-icon-cache -q -t -f "${target_home}/.local/share/icons/hicolor" >/dev/null 2>&1 || true
        if [[ -f "${target_home}/.local/share/icons/hicolor/icon-theme.cache" ]]; then
            chown "${target_user}:${target_group}" "${target_home}/.local/share/icons/hicolor/icon-theme.cache" 2>/dev/null || true
        fi
    fi
}

configure_reaper_plugin_paths() {
    local target_user=""
    local target_home=""
    local config_dir=""
    local ini_file=""

    target_user="$(target_user_from_env || true)"
    if [[ -z "${target_user}" ]]; then
        echo "Skipping REAPER user config seeding because neither CARACAL_INSTALLER_TARGET_USER nor SUDO_USER is set."
        return
    fi

    target_home="$(getent passwd "${target_user}" | cut -d: -f6)"
    if [[ -z "${target_home}" || ! -d "${target_home}" ]]; then
        echo "Could not resolve home directory for ${target_user}; skipping REAPER user config seeding."
        return
    fi

    config_dir="${target_home}/.config/REAPER"
    ini_file="${config_dir}/reaper.ini"

    install -d -m755 -o "${target_user}" -g "${target_user}" "${config_dir}"
    touch "${ini_file}"
    chown "${target_user}:${target_user}" "${ini_file}"

    set_reaper_ini_value "${ini_file}" "vstpath64" "${REAPER_VST_PATH}"
    set_reaper_ini_value "${ini_file}" "lv2path" "${REAPER_LV2_PATH}"
    set_reaper_ini_value "${ini_file}" "clappath" "${REAPER_CLAP_PATH}"
}

cleanup() {
    rm -rf "${workdir}"
}

trap cleanup EXIT

resolve_install_paths

echo "Installing REAPER from ${local_archive}..."
cp -f "${local_archive}" "${REAPER_ARCHIVE}"
mkdir -p "${REAPER_EXTRACT_ROOT}"
tar -xJf "${REAPER_ARCHIVE}" -C "${REAPER_EXTRACT_ROOT}"

REAPER_EXTRACT_DIR="$(find "${REAPER_EXTRACT_ROOT}" -maxdepth 2 -type f -name install-reaper.sh -printf '%h\n' | head -n 1 || true)"
if [[ -z "${REAPER_EXTRACT_DIR}" ]]; then
    echo "REAPER install-reaper.sh was not found in the archive." >&2
    exit 1
fi

cd "${REAPER_EXTRACT_DIR}"
./install-reaper.sh --install "${SYSTEM_PREFIX}"

mkdir -p "${LOCAL_PREFIX}/share/applications"
mkdir -p "${ICON_THEME_DIR}"
mkdir -p "${ICON_TARGET_DIR}"

desktop_source=""
for candidate in \
    "/root/.local/share/applications/cockos-reaper.desktop" \
    "/root/Desktop/cockos-reaper.desktop" \
    "${REAPER_EXTRACT_DIR}/cockos-reaper.desktop"
do
    if [ -f "${candidate}" ]; then
        desktop_source="${candidate}"
        break
    fi
done

if [ -n "${desktop_source}" ]; then
    install -m644 "${desktop_source}" "${DESKTOP_TARGET}"
else
    cat > "${DESKTOP_TARGET}" <<EOF
[Desktop Entry]
Name=REAPER
Comment=Digital Audio Workstation
Exec=${REAPER_INSTALL_DIR}/reaper %F
Icon=reaper
Terminal=false
Type=Application
Categories=AudioVideo;Audio;Recorder;Mixer;
MimeType=application/x-reaper-project;
StartupWMClass=REAPER
EOF
fi

icon_source=""
bundled_icon_source="$(resolve_bundled_reaper_icon || true)"
if [ -n "${bundled_icon_source}" ]; then
    icon_source="${bundled_icon_source}"
fi

for candidate in \
    "/root/.local/share/icons/hicolor/256x256/apps/reaper.png" \
    "/root/.local/share/icons/hicolor/128x128/apps/reaper.png" \
    "/root/.local/share/pixmaps/reaper.png" \
    "${REAPER_INSTALL_DIR}/reaper.png" \
    "${REAPER_EXTRACT_DIR}/reaper.png"
do
    if [ -n "${icon_source}" ]; then
        break
    fi
    if [ -f "${candidate}" ]; then
        icon_source="${candidate}"
        break
    fi
done

if [ -n "${icon_source}" ]; then
    install -m644 "${icon_source}" "${ICON_TARGET}"
    install -m644 "${icon_source}" "${ICON_COMPAT_TARGET}"
    install -m644 "${icon_source}" "${ICON_PIXMAP_TARGET}"
fi

sed -i \
    -e "s|/root/opt/REAPER|${REAPER_INSTALL_DIR}|g" \
    -e "s|Exec=/root/opt/REAPER/|Exec=${REAPER_INSTALL_DIR}/|g" \
    -e "s|Exec=/opt/REAPER/|Exec=${REAPER_INSTALL_DIR}/|g" \
    "${DESKTOP_TARGET}"

if [ -f "${ICON_TARGET}" ]; then
    if grep -q '^Icon=' "${DESKTOP_TARGET}"; then
        sed -i 's|^Icon=.*|Icon=cockos-reaper|' "${DESKTOP_TARGET}"
    else
        printf 'Icon=cockos-reaper\n' >> "${DESKTOP_TARGET}"
    fi
else
    if grep -q '^Icon=' "${DESKTOP_TARGET}"; then
        sed -i "s|^Icon=.*|Icon=${FALLBACK_ICON_NAME}|" "${DESKTOP_TARGET}"
    else
        printf 'Icon=%s\n' "${FALLBACK_ICON_NAME}" >> "${DESKTOP_TARGET}"
    fi
fi

if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "${LOCAL_PREFIX}/share/applications"
fi

if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t -f "${LOCAL_PREFIX}/share/icons/hicolor" || true
fi

if command -v kbuildsycoca6 >/dev/null 2>&1; then
    kbuildsycoca6 >/dev/null 2>&1 || true
fi

install_user_desktop_entry
configure_reaper_plugin_paths

echo "REAPER installed to ${REAPER_INSTALL_DIR}"
echo "Desktop entry written to ${LOCAL_PREFIX}/share/applications/"

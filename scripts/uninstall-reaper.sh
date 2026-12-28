#!/usr/bin/env bash
set -euo pipefail

for prefix in /opt /var/opt; do
    rm -rf "${prefix}/REAPER"
done

for prefix in /usr/local /var/usrlocal; do
    rm -f "${prefix}/share/applications/cockos-reaper.desktop"
    rm -f "${prefix}/share/pixmaps/reaper.png"
    rm -f "${prefix}/share/icons/hicolor/256x256/apps/cockos-reaper.png"
    rm -f "${prefix}/share/icons/hicolor/256x256/apps/reaper.png"

    if [ -d "${prefix}/share/applications" ] && command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "${prefix}/share/applications" || true
    fi

    if [ -d "${prefix}/share/icons/hicolor" ] && command -v gtk-update-icon-cache >/dev/null 2>&1; then
        gtk-update-icon-cache -q -t -f "${prefix}/share/icons/hicolor" || true
    fi
done

target_user="${CARACAL_INSTALLER_TARGET_USER:-${SUDO_USER:-}}"
if [ -n "${target_user}" ] && [ "${target_user}" != "root" ]; then
    target_home="$(getent passwd "${target_user}" | cut -d: -f6 || true)"
    if [ -n "${target_home}" ] && [ -d "${target_home}" ]; then
        user_apps_dir="${target_home}/.local/share/applications"
        rm -f "${user_apps_dir}/cockos-reaper.desktop"
        rm -f "${target_home}/.local/share/icons/hicolor/256x256/apps/cockos-reaper.png"
        rm -f "${target_home}/.local/share/icons/hicolor/256x256/apps/reaper.png"

        if [ -d "${user_apps_dir}" ] && command -v update-desktop-database >/dev/null 2>&1; then
            update-desktop-database "${user_apps_dir}" || true
        fi

        if [ -d "${target_home}/.local/share/icons/hicolor" ] && command -v gtk-update-icon-cache >/dev/null 2>&1; then
            gtk-update-icon-cache -q -t -f "${target_home}/.local/share/icons/hicolor" || true
        fi
    fi
fi

if command -v kbuildsycoca6 >/dev/null 2>&1; then
    kbuildsycoca6 >/dev/null 2>&1 || true
fi

echo "REAPER removed."

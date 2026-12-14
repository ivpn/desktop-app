#!/bin/sh

# Arguments:
#   $1 - DMG with the update
#   $2 - update file of this DMG (update.v2.json)
# Both files are given by an unprivileged process, so they are not trusted:
# the script works only with its own copies of them, which only root can change,
# and installs nothing until 'ivpn-update-verify' has accepted these copies.
_source_dmg_untrusted=$1
_update_file_untrusted=$2

_volume=""

_app_path="/Applications/IVPN.app"
_app_plist="${_app_path}/Contents/Info.plist"
_app_backup="${_app_path}.old"
_update_verify_bin="${_app_path}/Contents/MacOS/ivpn-update-verify"

# Folder for the copies of the DMG and the update file (only root can change its content)
_work_dir=""

# Ensure copied files are created with user-readable defaults even if parent process
# runs with a restrictive umask (e.g. 077).
umask 022

function echoerr
{
  echo "[!] ERROR: $@" 1>&2;
}

function UnmountDMG
{
    if [ ! -z "${_volume}" ] && [ -d "${_volume}" ]; then
        echo "[+] Unmounting '${_volume}' ..."
        hdiutil detach -quiet "${_volume}"
    fi
}

function RemoveBackup
{
    if [ -d "${_app_backup}" ]; then
        echo "[+] Removing old application backup '${_app_backup}' ..."
        rm -fr "${_app_backup}" || echoerr "Failed to remove the backup: $?"
    fi
}

function RestoreBackup
{
    if [ -d "${_app_backup}" ]; then
        echo "[+] Restoring application backup '${_app_backup}' -> '${_app_path}' ..."
        mv -f "${_app_backup}" "${_app_path}" || echoerr "Failed to restore the backup"
    fi
}

function CntAppRunningProcesses
{
    return `ps -eo comm | grep -v grep | grep -c "^/Applications/IVPN.app/Contents/MacOS/IVPN$"`
}

function KillAppProcess
{
    CntAppRunningProcesses
    _cnt=$?
    if [ "${_cnt}" != "0" ]; then
        echo "Killing application process ..."
        killall "IVPN"
        sleep 1

        CntAppRunningProcesses
        _cnt=$?
        if [ "${_cnt}" != "0" ]; then
            killall "IVPN"
        fi
    fi
}

function StartApp
{
    # Start app
    # Ensure application is started. If no - try to start it with some delay
    for i in 1 2 2 2 3 4 5 5 6; do # max - 30 seconds to wait
        echo "[+] Starting '${_app_path}' ..."
        sudo -u "$USER" open "${_app_path}"

        CntAppRunningProcesses
        _cnt=$?
        if [ "${_cnt}" != "0" ]; then
            echo "[ ] App started"
            return
        fi

        echo "[ ] Sleep '${i}' ..."
        sleep ${i}

        open "${_app_path}" # sencond try, without sudo (the 'sudo -u "$USER" ...' is not working in some cases, like for Standard macOS user)

        CntAppRunningProcesses
        _cnt=$?
        if [ "${_cnt}" != "0" ]; then
            echo "[ ] App started"
            return
        fi
        echo "[ ] Retry app start ..."
    done
    echo "[!] App NOT started"
}

function RemoveWorkDir
{
    if [ ! -z "${_work_dir}" ] && [ -d "${_work_dir}" ]; then
        rm -fr "${_work_dir}"
    fi
}

# Can be executed after the update is installed, but before the app is started. 
#
# What this function used to do:
# 1) Recursively set owner/group of all files in IVPN.app to root:wheel.
# 2) Recursively normalize permissions for all paths except
#    Contents/Resources/etc using: chmod a+rX,go-w
#    - add read for everyone
#    - add execute only to directories (and already executable files)
#    - remove write for group/others
# 3) Return non-zero on failure so update script could rollback.
#
# WARNING:
# Permission/ownership normalization from updater can conflict with daemon
# file-rights policy and silently create late regressions after updates.
# Example: static files in Contents/Resources/etc must keep strict modes
# expected by daemon checks (e.g. 0400). Broad chmod/chown logic may alter
# those assumptions over time.
#
# function FixInstalledAppPermissions
# {
#     chown -R root:wheel "${_app_path}" || return 1
#     find "${_app_path}" \
#         -path "${_app_path}/Contents/Resources/etc" -prune \
#         -o -exec chmod a+rX,go-w {} + || return 1
#     return 0
# }

if [ -z "${_source_dmg_untrusted}" ]; then
  echoerr "Source dmg file not defined."
  exit 64
fi

if [ -z "${_update_file_untrusted}" ]; then
  echoerr "Update file not defined."
  exit 64
fi

if [ ! -x "${_update_verify_bin}" ]; then
  echoerr "Update verifier not exists '${_update_verify_bin}'"
  exit 65
fi

if [ ! -f "${_source_dmg_untrusted}" ]; then
  echoerr "Source DMG file not exists '${_source_dmg_untrusted}'"
  exit 65
fi

if [ ! -f "${_update_file_untrusted}" ]; then
  echoerr "Update file not exists '${_update_file_untrusted}'"
  exit 65
fi

_app_version=`defaults read "${_app_plist}" CFBundleShortVersionString`
if [ -z "${_app_version}" ]; then
    echoerr "Unable to determine installed version"
    exit 69
fi

# The work folder is removed on every exit of the script
trap RemoveWorkDir EXIT
_work_dir=`mktemp -d /private/tmp/ivpn-update.XXXXXXXX`
if [ -z "${_work_dir}" ] || [ ! -d "${_work_dir}" ]; then
    echoerr "Failed to create the work folder"
    exit 73
fi
# readable by everyone (the DMG is mounted from here), writable only by the owner (see 'umask' above)
chmod 755 "${_work_dir}" || { echoerr "Failed to set access rights of the work folder"; exit 73; }

_source_dmg="${_work_dir}/update.dmg"
_update_file="${_work_dir}/update.v2.json"
cp "${_source_dmg_untrusted}" "${_source_dmg}" && cp "${_update_file_untrusted}" "${_update_file}" \
    || { echoerr "Failed to copy the update files"; exit 74; }

echo "[+] Verifying the update ..."
"${_update_verify_bin}" -info "${_update_file}" -installer "${_source_dmg}" -installed-version "${_app_version}" \
    || { echoerr "Update verification failed"; exit 60; }

echo "[+] Mounting '${_source_dmg}' ..."
# Mount and get volume name.
# awk '{ $1=""; $2=""; print substr($0,3)}' => print everything starting from column $3 (and skip leading 3 symbols, which are spaces)
#   Example: "/dev/disk3s1  Apple_HFS /Volumes/IVPN-3.9.32 1" => "/Volumes/IVPN-3.9.32 1"
_volume=`hdiutil attach -nobrowse "${_source_dmg}" | grep Volumes | awk '{ $1=""; $2=""; print substr($0,3)}'`
if [ -z "${_volume}" ]; then
    echoerr "Failed to mount: '${_source_dmg}'"
    exit 66
fi

_app_path_src="${_volume}/IVPN.app"
_app_plist_src="${_app_path_src}/Contents/Info.plist"

if [ ! -d "${_app_path_src}" ]; then
    echoerr "Source application file not exists: '${_app_path_src}'"
    UnmountDMG
    exit 67
fi

if [ -d "${_app_path}" ]; then

    echo "[+] Checking versions ..."
    _app_version_src=`defaults read "${_app_plist_src}" CFBundleShortVersionString`

    if [ -z "${_app_version_src}" ]; then
        echoerr "Unable to determine update version"
        UnmountDMG
        exit 68
    fi

    if [ "${_app_version}" == "${_app_version_src}" ]; then
        echoerr "Nothing to update (the version of the update is the same as currently installed)"
        UnmountDMG
        exit 70
    fi

    RemoveBackup
    echo "[+] Backup old application '${_app_path}' -> '${_app_backup}'"
    mv -f "${_app_path}" "${_app_backup}" || { echoerr "Failed to make a backup"; UnmountDMG; exit 71; }
fi

echo "[+] Copying ..."
cp -R "${_app_path_src}" "${_app_path}" || { echoerr "Failed to install the update"; RestoreBackup; UnmountDMG; exit 72; }

RemoveBackup
UnmountDMG

# Normally, the app have to be stopped on the current moment (app have to be stopped before calling the script)
# Here we just ensuring that app really closed. If no - forcing it to close
KillAppProcess

# Start app
# Ensure application is started. If no - try to start it with some delay
StartApp

exit 0

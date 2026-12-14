//
//  UI for IVPN Client Desktop
//  https://github.com/ivpn/desktop-app
//
//  Created by Stelnykovych Alexandr.
//  Copyright (c) 2023 IVPN Limited.
//
//  This file is part of the UI for IVPN Client Desktop.
//
//  The UI for IVPN Client Desktop is free software: you can redistribute it and/or
//  modify it under the terms of the GNU General Public License as published by the Free
//  Software Foundation, either version 3 of the License, or (at your option) any later version.
//
//  The UI for IVPN Client Desktop is distributed in the hope that it will be useful,
//  but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY
//  or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU General Public License for more
//  details.
//
//  You should have received a copy of the GNU General Public License
//  along with the UI for IVPN Client Desktop. If not, see <https://www.gnu.org/licenses/>.
//

import client from "@/daemon-client";
import config from "@/config";
import store from "@/store";
import { AppUpdateStage } from "@/store/types";
import { IsNewVersion } from "./helper";
import { Platform, PlatformEnum } from "@/platform/platform";
import {
  VerifyUpdateInfo,
  VerifyUpdateInstaller,
} from "@/helpers/main_signature";

const os = require("os");

let DownloadUpdateCancelled = false;
let DownloadRequest = null;

export async function CheckUpdates(isAutomaticCheck, isBetaProgram) {
  // get info default update info
  let defUpdInf = await checkUpdates();

  // get info about 'beta' update
  if (isBetaProgram === true) {
    let betaUpdInf = await checkUpdates(client.AppUpdateInfoType.Beta);
    if (betaUpdInf) {
      betaUpdInf.beta = true;
      if (!defUpdInf) defUpdInf = betaUpdInf;
      else {
        if (IsNewVersion(defUpdInf.generic.version, betaUpdInf.generic.version))
          defUpdInf = betaUpdInf;
      }
    }
  }

  if (isAutomaticCheck == true) return defUpdInf;
  else {
    // 'manual' update info
    const manualUpdInf = await checkUpdates(client.AppUpdateInfoType.Manual);
    if (!manualUpdInf) return defUpdInf;
    if (!defUpdInf) return manualUpdInf;

    if (IsNewVersion(defUpdInf.generic.version, manualUpdInf.generic.version))
      return manualUpdInf;
    return defUpdInf;
  }
}

async function checkUpdates(appUpdateType) {
  try {
    let updatesInfoData = await client.GetAppUpdateInfo(appUpdateType);

    if (!updatesInfoData || !updatesInfoData.updateInfoRespRaw) return null;

    // The update file (update.v2.json) is not trusted and is not parsed here:
    // only its "generic" value, as verified and returned by the tool, is used.
    const updateFileRaw = `${updatesInfoData.updateInfoRespRaw}`;
    const generic = JSON.parse(await VerifyUpdateInfo(updateFileRaw));

    if (!generic || !generic.version) return null;
    return {
      generic: generic,
      // not part of the server JSON: the update file itself, needed to verify the installer
      _updateFileRaw: updateFileRaw,
    };
  } catch (e) {
    if (e instanceof SyntaxError)
      console.error("[updater] parsing update file info error: ", e.message);
    else console.error("[updater] error: ", e);

    return null;
  }
}

export function IsNewerVersion(updatesInfo, currDaemonVer, currUiVer) {
  if (!updatesInfo || !updatesInfo.generic) return false;

  return (
    IsNewVersion(currDaemonVer, updatesInfo.generic.version) ||
    IsNewVersion(currUiVer, updatesInfo.generic.version)
  );
}

export function IsNeedSkipThisVersion(updatesInfo) {
  var settings = store.state.settings;
  return (
    settings.skipAppUpdate &&
    updatesInfo.generic &&
    settings.skipAppUpdate.genericVersion &&
    settings.skipAppUpdate.genericVersion == updatesInfo.generic.version
  );
}

// minOsVersion format: "X", "X.Y", or "X.Y.Z"  (e.g. "12" = macOS 12+, "10.0.19041" = Win10 build 19041+)
export function IsOsCompatible(updatesInfo) {
  const minVer = updatesInfo?.generic?.minOsVersion;
  if (!minVer) return true;
  try {
    return !IsNewVersion(process.getSystemVersion(), minVer);
  } catch (e) {
    console.warn("[updater] OS version check failed:", e);
    return true; // fail-open: never silently block an update
  }
}

function setState(updateState) {
  // logging
  try {
    if (store.state.uiState.appUpdateProgress.state !== updateState.state) {
      let stateStr = `Update state: ${updateState.state}`;
      if (updateState.state === AppUpdateStage.Error)
        stateStr += ` (${updateState.error})`;
      console.log(stateStr);
    }
  } catch (e) {
    console.error(e);
  }

  // set state
  store.commit("uiState/appUpdateProgress", updateState);
}

export async function CancelDownload() {
  try {
    DownloadUpdateCancelled = true;
    if (DownloadRequest) DownloadRequest.destroy();
    DownloadRequest = null;
  } catch (e) {
    console.warn(e);
  }
}

async function installWindows(updateProgress) {
  let spawn = require("child_process").spawn;

  let cmd = spawn(updateProgress.readyToInstallBinary, null, {
    shell: true,
    stdio: "ignore",
    detached: true,
  });

  cmd.on("close", (code) => {
    console.log(`[DEBUG updater] installer exited with code ${code}`);
    if (code != 0) {
      setState({
        state: AppUpdateStage.Error,
        error: `failed (${code})`,
      });
    }
  });
}

async function installMacOS(updateProgress) {
  let spawn = require("child_process").spawn;

  let cmd = spawn(
    "/Applications/IVPN.app/Contents/MacOS/IVPN Installer.app/Contents/MacOS/IVPN Installer",
    [
      "--update",
      updateProgress.readyToInstallBinary,
      updateProgress.readyToInstallUpdateFile,
    ],
    {
      stdio: "ignore",
      detached: true,
    }
  );

  cmd.on("close", (code) => {
    console.log(`[DEBUG updater] installer exited with code ${code}`);
    if (code != 0) {
      setState({
        state: AppUpdateStage.Error,
        error: `failed (${code})`,
      });
    }
  });
}

export async function Install() {
  let updateProgress = store.state.uiState.appUpdateProgress;
  if (
    !updateProgress ||
    !updateProgress.readyToInstallBinary ||
    !updateProgress.readyToInstallUpdateFile ||
    updateProgress.state != AppUpdateStage.ReadyToInstall
  ) {
    setState(null);
    return;
  }

  console.log(
    "INSTALLING :",
    updateProgress.readyToInstallBinary,
    updateProgress.readyToInstallUpdateFile
  );

  setState({
    state: AppUpdateStage.Installing,
  });

  try {
    // verifying the update before start
    try {
      // The update must be newer than the installed version: the version of the daemon
      // (the daemon and the UI are installed together)
      const installedVersion = store.state.daemonVersion;
      if (!installedVersion) throw new Error("daemon version undefined");

      await VerifyUpdateInstaller(
        updateProgress.readyToInstallUpdateFile,
        updateProgress.readyToInstallBinary,
        installedVersion
      );
    } catch (err) {
      console.error("[updater] update verification failed: ", err);
      setState({
        state: AppUpdateStage.Error,
        error: "Unable to start update: verification error",
      });
      return;
    }

    // START INSTALL
    if (Platform() === PlatformEnum.Windows) {
      installWindows(updateProgress);
    } else if (Platform() === PlatformEnum.macOS) {
      installMacOS(updateProgress);
    } else {
      throw new Error(
        "Automatic updates installation is not supported for this platform"
      );
    }
  } catch (err) {
    setState({
      state: AppUpdateStage.Error,
      error: "Unable to start update: " + err,
    });
  }
  return true;
}

export async function Upgrade(latestVersionInfo) {
  if (!latestVersionInfo) {
    console.error("Upgrade skipped: no information about latest version");
    return null;
  }

  DownloadUpdateCancelled = false;
  DownloadRequest = null;

  try {
    if (!latestVersionInfo.generic || !latestVersionInfo.generic.downloadLink) {
      // if not enough information about update - just open website (applications download page)
      require("electron").shell.openExternal(config.URLApps);
    } else {
      // Start downloading an update binary
      let onDownloadProgress = function (contentLength, received) {
        setState({
          state: AppUpdateStage.Downloading,
          downloadStatus: {
            contentLength: contentLength,
            downloaded: received,
          },
        });
      };

      setState({
        state: AppUpdateStage.Downloading,
      });
      // DOWNLOAD BINARY
      let downloadedFile = null;
      try {
        downloadedFile = await Download(
          latestVersionInfo.generic.downloadLink,
          onDownloadProgress
        );
      } catch (error) {
        // failed to download (or failed or save) binary
        // (a cancelled download also ends here; it is handled below)
        if (!DownloadUpdateCancelled) {
          setState({
            state: AppUpdateStage.Error,
            error: "Failed to download binary. Check connectivity",
          });
          return;
        }
      }

      if (DownloadUpdateCancelled) {
        setState({
          state: AppUpdateStage.CancelledDownload,
        });
        return;
      }

      // SAVE THE UPDATE FILE
      // (the file which describes the downloaded binary; both are verified before the installation)
      const updateFile = downloadedFile + ".update.v2.json";
      try {
        if (!latestVersionInfo._updateFileRaw)
          throw new Error("no update file data");
        require("fs").writeFileSync(
          updateFile,
          latestVersionInfo._updateFileRaw
        );
      } catch (error) {
        console.error("[updater] failed to save the update file: ", error);
        setState({
          state: AppUpdateStage.Error,
          error: "Failed to save update information",
        });
        return;
      }

      // ready to install
      setState({
        state: AppUpdateStage.ReadyToInstall,
        readyToInstallBinary: downloadedFile,
        readyToInstallUpdateFile: updateFile,
      });
    }
  } catch (e) {
    console.error(e);
  }
}

// Downloads the file into the temporary folder. Returns the path of the downloaded file.
// The returned promise is always settled:
//  - resolved: when all data is written and the file is closed;
//  - rejected: when the download failed or was cancelled (the request is stopped then).
async function Download(link, onProgress) {
  return await new Promise((resolve, reject) => {
    try {
      var path = require("path");
      var fs = require("fs");
      var https = require("https");
      var stream = require("stream");

      let filename = link.substring(link.lastIndexOf("/") + 1);
      let outFilePath = path.join(os.tmpdir(), filename);

      // define timestamp variable of last time reported progress
      let lastProgressReported = new Date().getTime();

      let isConnectionEstablished = false;
      const request = https
        .get(link, (res) => {
          if (res.statusCode != 200) {
            request.destroy();
            if (DownloadRequest === request) DownloadRequest = null;
            reject(new Error(`StatusCode: ${res.statusCode}`));
            return;
          }

          isConnectionEstablished = true;

          // Write to file.
          // The callback is called once: after all data is written and the file is closed,
          // or with an error (connection lost, download cancelled, failed to write the file).
          stream.pipeline(res, fs.createWriteStream(outFilePath), (err) => {
            if (DownloadRequest === request) DownloadRequest = null;
            if (err) {
              console.log("Download error:", err);
              request.destroy();
              reject(err);
              return;
            }
            resolve(outFilePath);
          });

          let contentLength = res.headers["content-length"];
          let received = 0;

          // listening for progress event
          res.on("data", (d) => {
            received += d.length;

            // check if progress should be reported: we report progress every 50 ms
            let now = new Date().getTime();
            if (now - lastProgressReported < 50) return;
            lastProgressReported = now;

            if (onProgress) onProgress(contentLength, received);
          });
        })
        .on("error", (e) => {
          console.log("Download error:", e);
          if (DownloadRequest === request) DownloadRequest = null;
          reject(e);
        });
      DownloadRequest = request;

      setTimeout(() => {
        if (isConnectionEstablished != true && !request.destroyed) {
          console.log("Connection to server: timeout");
          request.destroy(new Error("Connection timeout"));
        }
      }, 5000);

      request.setTimeout(10000, function () {
        console.log("Download timeout");
        request.destroy(new Error("Timeout"));
      });
    } catch (e) {
      reject(e);
    }
  });
}

import { Platform, PlatformEnum } from "@/platform/platform";
import { app } from "electron";
import path from "path";

const os = require("os");

async function winInstallFolder() {
  return await new Promise((resolve, reject) => {
    let Registry = require("winreg");
    let regKey = new Registry({
      hive: Registry.HKLM,
      key: "\\Software\\IVPN Client",
    });

    regKey.get(Registry.DEFAULT_VALUE, function (err, item) {
      if (err) reject(`Error reading installation path (registry):${err}`);
      else resolve(item.value);
    });
  });
}

// Returns: null - if we are not running in Snap environment,
// otherwise it returns values of Snap sandbox environment variables
export function GetLinuxSnapEnvVars() {
  if (process.env.SNAP && process.env.SNAP_COMMON && process.env.SNAP_DATA) {
    if (app.getAppPath().startsWith(process.env.SNAP)) {
      return {
        SNAP: process.env.SNAP,
        SNAP_COMMON: process.env.SNAP_COMMON,
        SNAP_DATA: process.env.SNAP_DATA,
      };
    }
  }
}

export async function GetPortInfoFilePath() {
  switch (Platform()) {
    case PlatformEnum.macOS:
      return "/Library/Application Support/IVPN/port.txt";
    case PlatformEnum.Linux: {
      const snapVars = GetLinuxSnapEnvVars();
      if (snapVars != null) {
        console.log("SNAP environment detected!");
        return path.join(snapVars.SNAP_COMMON, "/opt/ivpn/mutable/port.txt");
      }
      return "/etc/opt/ivpn/mutable/port.txt"; 
    }
    case PlatformEnum.Windows: {
      let dir = await winInstallFolder();
      return `${dir}\\etc\\port.txt`;
    }
    default:
      throw new Error(`Not supported platform: '${os.platform()}'`);
  }
}

// The tool that verifies an application update (see the 'update-verify' module)
export async function GetUpdateVerifyBinaryPath() {
  switch (Platform()) {
    case PlatformEnum.macOS:
      return "/Applications/IVPN.app/Contents/MacOS/ivpn-update-verify";
    case PlatformEnum.Windows: {
      let dir = await winInstallFolder();
      return `${dir}\\ivpn-update-verify.exe`;
    }
    default:
      throw new Error(`Not supported platform: '${os.platform()}'`);
  }
}

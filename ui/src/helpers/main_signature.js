const fs = require("fs");
const os = require("os");
const path = require("path");

import { GetUpdateVerifyBinaryPath } from "./main_platform";

// Application updates are verified by the 'ivpn-update-verify' tool (see the 'update-verify' module):
// the signatures of the update file (RSA and Ed25519), its target platform and architecture,
// the SHA-256 of the installer, and that the update is newer than the installed version.
// The tool exits with code 0 only when everything it was asked to check is correct.

// Runs the tool. Returns its standard output.
// Throws when the tool could not be started or when the verification failed.
async function runUpdateVerify(args) {
  const bin = await GetUpdateVerifyBinaryPath();

  return new Promise((resolve, reject) => {
    require("child_process").execFile(
      bin,
      args,
      // maxBuffer: the tool does not read update files larger than 1 MiB
      { windowsHide: true, maxBuffer: 2 * 1024 * 1024 },
      (error, stdout, stderr) => {
        if (error) {
          const reason = stderr ? `${stderr}`.trim() : "";
          reject(new Error(`[ivpn-update-verify] ${reason || error.message}`));
          return;
        }
        resolve(stdout);
      }
    );
  });
}

// Verifies the update file (the content of 'update.v2.json').
// Returns its verified "generic" value (JSON text): the only data of the file that may be used.
// Throws when the verification failed.
export async function VerifyUpdateInfo(updateFileData) {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "ivpn-update-"));
  try {
    const updateFile = path.join(tmpDir, "update.v2.json");
    fs.writeFileSync(updateFile, updateFileData);

    return await runUpdateVerify(["-info", updateFile]);
  } finally {
    try {
      fs.rmSync(tmpDir, { recursive: true, force: true });
    } catch (e) {
      console.warn(e);
    }
  }
}

// Verifies the update file, and that 'installerFile' is the installer of this update
// and that the update is newer than 'installedVersion'.
// Throws when the verification failed.
export async function VerifyUpdateInstaller(
  updateFile,
  installerFile,
  installedVersion
) {
  await runUpdateVerify([
    "-info",
    updateFile,
    "-installer",
    installerFile,
    "-installed-version",
    installedVersion,
  ]);
}

# ivpn-update-verify

A small command-line tool that verifies an update of the IVPN application before it is installed.
It is a separate Go module without dependencies (standard library only).

The in-app updater downloads an update file (`update.v2.json`) and the installer that the file describes.
The tool checks that:

- the update file is signed by **all** IVPN update-signing keys (RSA and Ed25519);
- the update is made for this platform and architecture;
- the installer is exactly the file that the signed update file names (SHA-256);
- the update is newer than the installed version.

The tool only reads the given files: it downloads, changes and installs nothing.

## Usage

```sh
# Verify the update file; prints its verified "generic" value
ivpn-update-verify -info <update file>

# The same, plus the installer and the version check; prints nothing
ivpn-update-verify -info <update file> -installer <file> -installed-version <X.Y.Z>

# Print the message that the update-signing keys have to sign (for the release scripts)
ivpn-update-verify -signed-message <update file>
```

Exit code `0` means a successful verification. Any failure gives exit code `1` and the reason on stderr.
Run `ivpn-update-verify -h` for all options.

## Update file

```json
{
  "generic": {
    "version": "3.17.0",
    "platform": "darwin",
    "arch": "arm64",
    "downloadLink": "https://...",
    "sha256": "<SHA-256 of the installer, lowercase hex>",
    "releaseNotes": []
  },
  "signatures": {
    "rsa-1": "<base64>",
    "ed25519-1": "<base64>"
  }
}
```

Each key signs the same message:

```text
ivpn-update-v2
<SHA-256 of the "generic" value, lowercase hex>
```

The hash is taken over the bytes of the `generic` value exactly as they are in the file.
A signed file must therefore not be edited or re-formatted: change the unsigned content and sign it again.

## Layout

| Path | Content |
| --- | --- |
| [main.go](main.go) | The command-line tool |
| [appupdate/](appupdate/) | The verification package |
| [appupdate/keys/](appupdate/keys/) | The public keys of the update-signing keys; they are compiled into the tool |

## Build and test

```sh
CGO_ENABLED=0 go build -o ivpn-update-verify .
go test ./...
```

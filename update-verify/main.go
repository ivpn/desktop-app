//
//  Update verifier for IVPN Client Desktop
//  https://github.com/ivpn/desktop-app
//
//  Created by Stelnykovych Alexandr.
//  Copyright (c) 2026 IVPN Limited.
//
//  This file is part of the Update verifier for IVPN Client Desktop.
//
//  The Update verifier for IVPN Client Desktop is free software: you can redistribute it and/or
//  modify it under the terms of the GNU General Public License as published by the Free
//  Software Foundation, either version 3 of the License, or (at your option) any later version.
//
//  The Update verifier for IVPN Client Desktop is distributed in the hope that it will be useful,
//  but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY
//  or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU General Public License for more
//  details.
//
//  You should have received a copy of the GNU General Public License
//  along with the Update verifier for IVPN Client Desktop. If not, see <https://www.gnu.org/licenses/>.
//

// ivpn-update-verify verifies an update of the IVPN application before it is
// installed. See 'usage' for details.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/ivpn/desktop-app/update-verify/appupdate"
)

// An update file is a few kilobytes. The limit only stops reading something that is not an update file.
const maxUpdateFileSize = 1024 * 1024

const usage = `ivpn-update-verify - verifies an update of the IVPN application before it is installed.

The in-app updater downloads an update file ("update.v2.json") and the installer
that the file describes. This tool checks that the update file is signed by all
IVPN update-signing keys (RSA and Ed25519; the public keys are compiled in) and
that the installer is exactly the file the signed update file names.
It only reads the given files: it downloads, changes and installs nothing.

Usage:
    ivpn-update-verify -info <update file> [-target <platform>/<arch>]
        Checks the signatures of the update file and that it is made for this
        platform and architecture. Prints its verified "generic" value.

    ivpn-update-verify -info <update file> -installer <file> -installed-version <X.Y.Z>
                       [-target <platform>/<arch>]
        The same, and checks that <file> is the installer of this update (SHA-256)
        and that the update is newer than the installed version. Prints nothing.

    ivpn-update-verify -signed-message <update file>
        Prints the message that the update-signing keys have to sign.
        The file does not need to contain signatures. For the release scripts.

Options:
    -info <update file>            the signed update file ("update.v2.json")
    -installer <file>              the downloaded installer
    -installed-version <X.Y.Z>     version of the installed application (numbers separated by dots)
    -target <platform>/<arch>      check an update made for another target than this binary,
                                   e.g. windows/amd64, darwin/arm64 (for the release scripts)
    -signed-message <update file>  cannot be combined with other options

Exit code: 0 - success; 1 - failure (the reason is printed to stderr)`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, usage)
		} else {
			fmt.Fprintln(os.Stderr, "ERROR:", err)
		}
		// Also for help: exit code 0 must mean nothing but a successful verification
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("ivpn-update-verify", flag.ContinueOnError)
	// The descriptions of the options are in 'usage'
	infoFile := flags.String("info", "", "")
	installerFile := flags.String("installer", "", "")
	installedVersion := flags.String("installed-version", "", "")
	signedMessageFile := flags.String("signed-message", "", "")
	target := flags.String("target", runtime.GOOS+"/"+runtime.GOARCH, "")
	flags.SetOutput(io.Discard) // errors and the usage are printed by main
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w\n\n%s", err, usage)
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument '%s'", flags.Arg(0))
	}

	// Mode for the release scripts: print the message to sign
	if *signedMessageFile != "" {
		if flags.NFlag() != 1 {
			return errors.New("-signed-message cannot be combined with other options")
		}
		return printSignedMessage(*signedMessageFile, stdout)
	}

	if *infoFile == "" {
		return errors.New("-info or -signed-message is required")
	}
	if (*installerFile == "") != (*installedVersion == "") {
		return errors.New("-installer and -installed-version must be used together")
	}
	platform, arch, ok := strings.Cut(*target, "/")
	if !ok || platform == "" || arch == "" {
		return fmt.Errorf("-target '%s': expected <platform>/<arch>", *target)
	}

	// Both verification modes: the signatures and the target of the update file
	updateFile, err := readUpdateFile(*infoFile)
	if err != nil {
		return err
	}
	info, err := appupdate.Verify(updateFile)
	if err != nil {
		return err
	}
	if err := info.CheckTarget(platform, arch); err != nil {
		return err
	}

	// No installer given: print the verified content of the update file
	if *installerFile == "" {
		_, err := stdout.Write(info.Generic)
		return err
	}

	// Installer given: check the version (cheap) before hashing the installer
	if err := info.CheckNewerThan(*installedVersion); err != nil {
		return err
	}
	return info.CheckInstaller(*installerFile)
}

func printSignedMessage(updateFilePath string, stdout io.Writer) error {
	updateFile, err := readUpdateFile(updateFilePath)
	if err != nil {
		return err
	}
	message, err := appupdate.SignedMessage(updateFile)
	if err != nil {
		return err
	}
	_, err = stdout.Write(message)
	return err
}

func readUpdateFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUpdateFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxUpdateFileSize {
		return nil, fmt.Errorf("'%s' is too large for an update file", path)
	}
	return data, nil
}

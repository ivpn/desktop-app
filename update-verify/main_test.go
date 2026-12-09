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

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testGeneric = `{ "version": "3.17.0", "platform": "darwin", "arch": "arm64", "sha256": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" }`

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "update.v2.json")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSignedMessage(t *testing.T) {
	sum := sha256.Sum256([]byte(testGeneric))
	want := "ivpn-update-v2\n" + hex.EncodeToString(sum[:]) + "\n"

	var stdout bytes.Buffer
	err := run([]string{"-signed-message", writeFile(t, `{ "generic": `+testGeneric+` }`)}, &stdout)
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", stdout.String(), want)
	}
}

// Nothing can be signed with the real keys here, so only the failures are tested.
// Every failure must leave stdout empty: the caller uses the output as verified data.
func TestFailures(t *testing.T) {
	// signatures that cannot be valid
	notSigned := writeFile(t, `{ "generic": `+testGeneric+`, "signatures": { "rsa-1": "AAAA", "ed25519-1": "AAAA" } }`)
	large := writeFile(t, strings.Repeat(" ", maxUpdateFileSize+1))

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"no arguments", nil, "-info or -signed-message is required"},
		{"unknown option", []string{"-unknown"}, "flag provided but not defined"},
		{"help", []string{"-h"}, "help requested"},
		{"positional argument", []string{"-info", notSigned, "file"}, "unexpected argument 'file'"},
		{"file not exists", []string{"-info", filepath.Join(t.TempDir(), "not-existing")}, "not-existing"},
		{"file too large", []string{"-info", large}, "is too large for an update file"},
		{"not signed", []string{"-info", notSigned}, "signature 'rsa-1' is not valid"},
		{"not signed, with installer", []string{"-info", notSigned, "-installer", notSigned, "-installed-version", "3.16.0"}, "signature 'rsa-1' is not valid"},
		{"installer without version", []string{"-info", notSigned, "-installer", notSigned}, "-installer and -installed-version must be used together"},
		{"version without installer", []string{"-info", notSigned, "-installed-version", "3.16.0"}, "-installer and -installed-version must be used together"},
		{"bad target", []string{"-info", notSigned, "-target", "darwin"}, "expected <platform>/<arch>"},
		{"signed message with other options", []string{"-signed-message", notSigned, "-info", notSigned}, "-signed-message cannot be combined with other options"},
		{"signed message of a bad file", []string{"-signed-message", writeFile(t, `{ "generic": {} }`)}, `"generic.version" is missing`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout bytes.Buffer
			err := run(test.args, &stdout)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("error '%v', want '%s'", err, test.wantErr)
			}
			if stdout.Len() != 0 {
				t.Errorf("output on failure: %s", stdout.String())
			}
		})
	}
}

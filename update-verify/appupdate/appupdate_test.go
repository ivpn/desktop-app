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

package appupdate

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testInstallerContent = "installer content"

// testGeneric is a "generic" value as the release scripts write it.
var testGeneric = `{
    "version": "3.17.0",
    "platform": "darwin",
    "arch": "arm64",
    "minOsVersion": "12",
    "downloadLink": "https://repo.ivpn.net/macos/bin/IVPN-3.17.0-arm64.dmg",
    "sha256": "` + sha256Hex([]byte(testInstallerContent)) + `",
    "releaseNotes": [
      { "type": "new", "description": "Description with \"quotes\" and { braces }" }
    ]
  }`

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// testSigner holds the private keys of the test keys 'rsa-1' and 'ed25519-1'.
type testSigner struct {
	rsaKey     *rsa.PrivateKey
	ed25519Key ed25519.PrivateKey
}

func newTestSigner(t *testing.T) *testSigner {
	t.Helper()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	_, ed25519Key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &testSigner{rsaKey: rsaKey, ed25519Key: ed25519Key}
}

func (s *testSigner) trustedKeys() []trustedKey {
	return []trustedKey{
		{id: "rsa-1", key: &s.rsaKey.PublicKey},
		{id: "ed25519-1", key: s.ed25519Key.Public()},
	}
}

// sign returns the base64 signatures of both keys for a "generic" value.
// The signed message is built here independently of the tested code.
func (s *testSigner) sign(t *testing.T, generic string) (rsaSignature, ed25519Signature string) {
	t.Helper()
	message := []byte("ivpn-update-v2\n" + sha256Hex([]byte(generic)) + "\n")

	digest := sha256.Sum256(message)
	rsaSig, err := rsa.SignPKCS1v15(rand.Reader, s.rsaKey, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(rsaSig),
		base64.StdEncoding.EncodeToString(ed25519.Sign(s.ed25519Key, message))
}

func updateFile(generic, signatures string) []byte {
	return []byte("{\n  \"generic\": " + generic + ",\n  \"signatures\": " + signatures + "\n}\n")
}

// signedUpdateFile returns a correctly signed update file.
func (s *testSigner) signedUpdateFile(t *testing.T, generic string) []byte {
	t.Helper()
	rsaSignature, ed25519Signature := s.sign(t, generic)
	return updateFile(generic, `{ "rsa-1": "`+rsaSignature+`", "ed25519-1": "`+ed25519Signature+`" }`)
}

func TestVerifyValid(t *testing.T) {
	signer := newTestSigner(t)

	info, err := verify(signer.signedUpdateFile(t, testGeneric), signer.trustedKeys())
	if err != nil {
		t.Fatal(err)
	}
	if string(info.Generic) != testGeneric {
		t.Errorf("Generic is not the signed value:\n%s", info.Generic)
	}
	if info.Version != "3.17.0" || info.Platform != "darwin" || info.Arch != "arm64" ||
		info.SHA256 != sha256Hex([]byte(testInstallerContent)) {
		t.Errorf("unexpected info: %+v", info)
	}
}

func TestVerifySignatures(t *testing.T) {
	signer := newTestSigner(t)
	otherSigner := newTestSigner(t)
	rsaSignature, ed25519Signature := signer.sign(t, testGeneric)
	otherRsaSignature, otherEd25519Signature := otherSigner.sign(t, testGeneric)
	valid := `"rsa-1": "` + rsaSignature + `", "ed25519-1": "` + ed25519Signature + `"`

	tests := []struct {
		name       string
		file       []byte
		wantErr    string // empty: the file must be accepted
		trustedSet []trustedKey
	}{
		{name: "unknown signature entry is ignored",
			file: updateFile(testGeneric, `{ "new-key-2": 12345, `+valid+` }`)},
		{name: "unknown top-level member is ignored",
			file: []byte(`{ "comment": "text", "generic": ` + testGeneric + `, "signatures": { ` + valid + ` } }`)},

		{name: "no signatures",
			file:    []byte(`{ "generic": ` + testGeneric + ` }`),
			wantErr: `"signatures" is missing`},
		{name: "RSA signature missing",
			file:    updateFile(testGeneric, `{ "ed25519-1": "`+ed25519Signature+`" }`),
			wantErr: "signature 'rsa-1' is missing"},
		{name: "Ed25519 signature missing",
			file:    updateFile(testGeneric, `{ "rsa-1": "`+rsaSignature+`" }`),
			wantErr: "signature 'ed25519-1' is missing"},
		{name: "RSA signature of another key",
			file:    updateFile(testGeneric, `{ "rsa-1": "`+otherRsaSignature+`", "ed25519-1": "`+ed25519Signature+`" }`),
			wantErr: "signature 'rsa-1' is not valid"},
		{name: "Ed25519 signature of another key",
			file:    updateFile(testGeneric, `{ "rsa-1": "`+rsaSignature+`", "ed25519-1": "`+otherEd25519Signature+`" }`),
			wantErr: "signature 'ed25519-1' is not valid"},
		{name: "signatures swapped",
			file:    updateFile(testGeneric, `{ "rsa-1": "`+ed25519Signature+`", "ed25519-1": "`+rsaSignature+`" }`),
			wantErr: "signature 'rsa-1' is not valid"},
		{name: "signature is empty",
			file:    updateFile(testGeneric, `{ "rsa-1": "", "ed25519-1": "`+ed25519Signature+`" }`),
			wantErr: "signature 'rsa-1' is not valid"},
		{name: "signature is not base64",
			file:    updateFile(testGeneric, `{ "rsa-1": "***", "ed25519-1": "`+ed25519Signature+`" }`),
			wantErr: "signature 'rsa-1' is not valid base64"},
		{name: "signature is not a string",
			file:    updateFile(testGeneric, `{ "rsa-1": 1, "ed25519-1": "`+ed25519Signature+`" }`),
			wantErr: "signature 'rsa-1' is not a string"},
		{name: "file signed by other keys",
			file:    otherSigner.signedUpdateFile(t, testGeneric),
			wantErr: "signature 'rsa-1' is not valid"},

		{name: "generic changed",
			file:    updateFile(strings.Replace(testGeneric, "3.17.0", "3.17.1", 1), `{ `+valid+` }`),
			wantErr: "is not valid"},
		{name: "one space added to generic",
			file:    updateFile(strings.Replace(testGeneric, `"version": `, `"version":  `, 1), `{ `+valid+` }`),
			wantErr: "is not valid"},

		{name: "no trusted keys",
			file:       updateFile(testGeneric, `{ `+valid+` }`),
			trustedSet: []trustedKey{},
			wantErr:    "no trusted keys"},

		{name: "not JSON", file: []byte("text"), wantErr: "not a valid JSON object"},
		{name: "empty", file: nil, wantErr: "not a valid JSON object"},
		{name: "not an object", file: []byte(`[1]`), wantErr: "not a valid JSON object"},
		{name: "null", file: []byte(`null`), wantErr: "not a valid JSON object"},
		{name: "data after the object",
			file:    append(updateFile(testGeneric, `{ `+valid+` }`), '{', '}'),
			wantErr: "not a valid JSON object"},
		{name: "generic missing", file: []byte(`{ "signatures": { ` + valid + ` } }`), wantErr: `"generic" is missing`},
		{name: "signatures is not an object",
			file:    updateFile(testGeneric, `"text"`),
			wantErr: `"signatures": not a valid JSON object`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			keys := signer.trustedKeys()
			if test.trustedSet != nil {
				keys = test.trustedSet
			}
			info, err := verify(test.file, keys)
			checkError(t, err, test.wantErr)
			if (err == nil) != (info != nil) {
				t.Errorf("info = %v with error '%v'", info, err)
			}
		})
	}
}

// Signed content that must be rejected nevertheless
func TestVerifyGenericContent(t *testing.T) {
	signer := newTestSigner(t)
	sha := sha256Hex([]byte(testInstallerContent))
	generic := func(members string) string { return "{ " + members + " }" }
	all := `"version": "3.17.0", "platform": "darwin", "arch": "arm64", "sha256": "` + sha + `"`

	tests := []struct {
		name    string
		generic string
		wantErr string
	}{
		{"all required fields", generic(all), ""},
		{"version missing", generic(`"platform": "darwin", "arch": "arm64", "sha256": "` + sha + `"`), `"generic.version" is missing`},
		{"platform missing", generic(`"version": "3.17.0", "arch": "arm64", "sha256": "` + sha + `"`), `"generic.platform" is missing`},
		{"arch missing", generic(`"version": "3.17.0", "platform": "darwin", "sha256": "` + sha + `"`), `"generic.arch" is missing`},
		{"sha256 missing", generic(`"version": "3.17.0", "platform": "darwin", "arch": "arm64"`), `"generic.sha256" is missing`},
		{"version is a number", generic(`"version": 3, "platform": "darwin", "arch": "arm64", "sha256": "` + sha + `"`), `"generic.version" is not a string`},
		{"platform is empty", generic(`"version": "3.17.0", "platform": "", "arch": "arm64", "sha256": "` + sha + `"`), `"generic.platform" is empty`},
		{"version is not a version", generic(`"version": "3.17.0-beta", "platform": "darwin", "arch": "arm64", "sha256": "` + sha + `"`), `"generic.version"`},
		{"sha256 too short", generic(`"version": "3.17.0", "platform": "darwin", "arch": "arm64", "sha256": "abc"`), `"generic.sha256" is not 64 lowercase hex characters`},
		{"sha256 in upper case", generic(`"version": "3.17.0", "platform": "darwin", "arch": "arm64", "sha256": "` + strings.ToUpper(sha) + `"`), `"generic.sha256" is not 64 lowercase hex characters`},
		{"generic is not an object", `"text"`, `"generic": not a valid JSON object`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := verify(signer.signedUpdateFile(t, test.generic), signer.trustedKeys())
			checkError(t, err, test.wantErr)

			// A file that would be rejected must not get signed
			_, err = SignedMessage([]byte(`{ "generic": ` + test.generic + ` }`))
			checkError(t, err, test.wantErr)
		})
	}
}

func TestSignedMessage(t *testing.T) {
	want := "ivpn-update-v2\n" + sha256Hex([]byte(testGeneric)) + "\n"
	if len(want) != 80 {
		t.Fatalf("the expected message is %d bytes", len(want))
	}

	unsigned := []byte("{\n  \"generic\": " + testGeneric + "\n}\n")
	message, err := SignedMessage(unsigned)
	if err != nil {
		t.Fatal(err)
	}
	if string(message) != want {
		t.Errorf("message of the unsigned file:\n%s\nwant:\n%s", message, want)
	}

	// the same message for the file with signatures
	message, err = SignedMessage(newTestSigner(t).signedUpdateFile(t, testGeneric))
	if err != nil {
		t.Fatal(err)
	}
	if string(message) != want {
		t.Errorf("message of the signed file:\n%s\nwant:\n%s", message, want)
	}
}

func TestCheckTarget(t *testing.T) {
	info := &Info{Platform: "darwin", Arch: "arm64"}
	if err := info.CheckTarget("darwin", "arm64"); err != nil {
		t.Error(err)
	}
	for _, target := range [][2]string{{"darwin", "amd64"}, {"windows", "arm64"}, {"windows", "amd64"}, {"Darwin", "arm64"}, {"", ""}} {
		if err := info.CheckTarget(target[0], target[1]); err == nil {
			t.Errorf("target %s/%s accepted", target[0], target[1])
		}
	}
}

func TestCheckInstaller(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	info := &Info{SHA256: sha256Hex([]byte(testInstallerContent))}

	if err := info.CheckInstaller(writeFile("installer", testInstallerContent)); err != nil {
		t.Error(err)
	}
	checkError(t, info.CheckInstaller(writeFile("changed", testInstallerContent+" ")), "is not the file of this update")
	checkError(t, info.CheckInstaller(writeFile("empty", "")), "is not the file of this update")
	checkError(t, info.CheckInstaller(dir), "is not a regular file")
	checkError(t, info.CheckInstaller(filepath.Join(dir, "not-existing")), "installer:")
}

func TestCheckNewerThan(t *testing.T) {
	tests := []struct {
		update, installed string
		wantErr           string
	}{
		{"3.17.0", "3.16.2", ""},
		{"3.17.0", "3.16.99", ""},
		{"3.17.1", "3.17", ""},
		{"4.0", "3.99.99", ""},
		{"3.10.0", "3.9.0", ""}, // numbers, not text
		{"3.17.0.1", "3.17.0", ""},

		{"3.17.0", "3.17.0", "is not newer"},
		{"3.17", "3.17.0", "is not newer"},
		{"3.17.0", "3.17", "is not newer"},
		{"3.17.0", "3.17.1", "is not newer"},
		{"3.17.0", "3.17.0.1", "is not newer"},
		{"3.9.0", "3.10.0", "is not newer"},
		{"03.017.0", "3.17.0", "is not newer"},

		{"3.17.0", "", "version is empty"},
		{"3.17.0", "3.16.2-beta", "is not a version"},
		{"3.17.0", "v3.16.2", "is not a version"},
		{"3.17.0", " 3.16.2", "is not a version"},
		{"3.17.0", "3..2", "is not a version"},
		{"3.17.0", "3.16.", "is not a version"},
		{"3.17.0", "+3.16", "is not a version"},
		{"3.17.0", "-3.16", "is not a version"},
		{"3.17.0", "99999999999999999999.1", "is not a version"},
		{"3.x", "3.16.2", "is not a version"},
	}

	for _, test := range tests {
		t.Run(test.update+" over "+test.installed, func(t *testing.T) {
			info := &Info{Version: test.update}
			checkError(t, info.CheckNewerThan(test.installed), test.wantErr)
		})
	}
}

// The keys that are compiled into the application
func TestTrustedKeys(t *testing.T) {
	keys, err := trustedKeys()
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Fatalf("%d trusted keys", len(keys))
	}

	rsaKey, ok := keys[0].key.(*rsa.PublicKey)
	if keys[0].id != "rsa-1" || !ok {
		t.Fatalf("unexpected first key: '%s' %T", keys[0].id, keys[0].key)
	}
	if rsaKey.N.BitLen() != 4096 {
		t.Errorf("RSA key has %d bits", rsaKey.N.BitLen())
	}
	if _, ok := keys[1].key.(ed25519.PublicKey); keys[1].id != "ed25519-1" || !ok {
		t.Fatalf("unexpected second key: '%s' %T", keys[1].id, keys[1].key)
	}

	// A file signed by other keys is rejected by the public entry point
	_, err = Verify(newTestSigner(t).signedUpdateFile(t, testGeneric))
	checkError(t, err, "signature 'rsa-1' is not valid")
}

// checkError checks that err contains wantErr; an empty wantErr means that no error is expected.
func checkError(t *testing.T, err error, wantErr string) {
	t.Helper()
	switch {
	case wantErr == "" && err != nil:
		t.Errorf("unexpected error: %v", err)
	case wantErr != "" && err == nil:
		t.Errorf("no error, want '%s'", wantErr)
	case wantErr != "" && !strings.Contains(err.Error(), wantErr):
		t.Errorf("error '%v', want '%s'", err, wantErr)
	}
}

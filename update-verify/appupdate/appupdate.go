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

// Package appupdate verifies the signed update file ("update.v2.json") of the
// in-app updater.
//
// File format:
//
//	{
//	  "generic":    { "version": ..., "platform": ..., "arch": ..., "sha256": ..., ... },
//	  "signatures": { "<key ID>": "<base64>", ... }
//	}
//
// Every trusted key signs the same message: a prefix line and a line with the
// SHA-256 (lowercase hex) of the "generic" value, byte for byte as it appears
// in the file. Nothing outside "generic" is signed.
package appupdate

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const signedMessagePrefix = "ivpn-update-v2"

// Info is the "generic" value of an update file.
type Info struct {
	// Generic is the value byte for byte as it appears in the file: the bytes that are signed.
	Generic json.RawMessage

	Version  string
	Platform string // "windows", "darwin"
	Arch     string // "amd64", "arm64"
	SHA256   string // of the installer; lowercase hex
}

// Verify checks the signatures of an update file against the trusted keys
// and returns its "generic" value.
func Verify(updateFile []byte) (*Info, error) {
	keys, err := trustedKeys()
	if err != nil {
		return nil, err
	}
	return verify(updateFile, keys)
}

// SignedMessage returns the message that the trusted keys have to sign
// for an update file. The file does not need to contain signatures.
func SignedMessage(updateFile []byte) ([]byte, error) {
	generic, _, err := parseUpdateFile(updateFile)
	if err != nil {
		return nil, err
	}
	// Do not let a file be signed that Verify would reject afterwards
	if _, err := parseGeneric(generic); err != nil {
		return nil, err
	}
	return signedMessage(generic), nil
}

// CheckTarget checks that the update is made for the given platform and architecture.
func (i *Info) CheckTarget(platform, arch string) error {
	if i.Platform != platform || i.Arch != arch {
		return fmt.Errorf("the update is for %s/%s, not for %s/%s", i.Platform, i.Arch, platform, arch)
	}
	return nil
}

// CheckInstaller checks that the file is the installer of this update.
func (i *Info) CheckInstaller(path string) error {
	// Refuse anything but a regular file before it is opened: opening a named pipe would block
	stat, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("installer: %w", err)
	}
	if !stat.Mode().IsRegular() {
		return fmt.Errorf("installer '%s' is not a regular file", path)
	}

	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("installer: %w", err)
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return fmt.Errorf("installer: %w", err)
	}
	if sum := hex.EncodeToString(hash.Sum(nil)); sum != i.SHA256 {
		return fmt.Errorf("installer '%s' is not the file of this update (SHA-256 is %s, expected %s)", path, sum, i.SHA256)
	}
	return nil
}

// CheckNewerThan checks that the version of the update is newer than the installed version.
func (i *Info) CheckNewerThan(installedVersion string) error {
	cmp, err := compareVersions(i.Version, installedVersion)
	if err != nil {
		return err
	}
	if cmp <= 0 {
		return fmt.Errorf("the update (version %s) is not newer than the installed version (%s)", i.Version, installedVersion)
	}
	return nil
}

func verify(updateFile []byte, keys []trustedKey) (*Info, error) {
	if len(keys) == 0 {
		return nil, errors.New("no trusted keys")
	}

	generic, signatures, err := parseUpdateFile(updateFile)
	if err != nil {
		return nil, err
	}
	if signatures == nil {
		return nil, errors.New(`update file: "signatures" is missing`)
	}

	message := signedMessage(generic)
	for _, key := range keys {
		if err := verifySignature(key, message, signatures); err != nil {
			return nil, err
		}
	}

	// The content is interpreted only now, when it is known to be signed
	return parseGeneric(generic)
}

func signedMessage(generic json.RawMessage) []byte {
	sum := sha256.Sum256(generic)
	return []byte(signedMessagePrefix + "\n" + hex.EncodeToString(sum[:]) + "\n")
}

// verifySignature requires a valid signature of the key. Signatures of other keys are not looked at.
func verifySignature(key trustedKey, message []byte, signatures map[string]json.RawMessage) error {
	rawSignature, ok := signatures[key.id]
	if !ok {
		return fmt.Errorf("signature '%s' is missing", key.id)
	}
	var signatureBase64 string
	if err := json.Unmarshal(rawSignature, &signatureBase64); err != nil {
		return fmt.Errorf("signature '%s' is not a string", key.id)
	}
	signature, err := base64.StdEncoding.DecodeString(signatureBase64)
	if err != nil {
		return fmt.Errorf("signature '%s' is not valid base64", key.id)
	}

	switch publicKey := key.key.(type) {
	case *rsa.PublicKey:
		digest := sha256.Sum256(message)
		if rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, digest[:], signature) != nil {
			return fmt.Errorf("signature '%s' is not valid", key.id)
		}
	case ed25519.PublicKey:
		if !ed25519.Verify(publicKey, message, signature) {
			return fmt.Errorf("signature '%s' is not valid", key.id)
		}
	default:
		return fmt.Errorf("trusted key '%s' has an unsupported type", key.id)
	}
	return nil
}

// parseUpdateFile returns the raw "generic" value and the members of "signatures"
// (nil if the file has no "signatures").
func parseUpdateFile(updateFile []byte) (generic json.RawMessage, signatures map[string]json.RawMessage, err error) {
	members, err := parseObject(updateFile)
	if err != nil {
		return nil, nil, fmt.Errorf("update file: %w", err)
	}

	generic, ok := members["generic"]
	if !ok {
		return nil, nil, errors.New(`update file: "generic" is missing`)
	}

	if rawSignatures, ok := members["signatures"]; ok {
		if signatures, err = parseObject(rawSignatures); err != nil {
			return nil, nil, fmt.Errorf(`update file: "signatures": %w`, err)
		}
	}
	return generic, signatures, nil
}

func parseGeneric(generic json.RawMessage) (*Info, error) {
	members, err := parseObject(generic)
	if err != nil {
		return nil, fmt.Errorf(`update file: "generic": %w`, err)
	}

	info := &Info{Generic: generic}
	for _, field := range []struct {
		name string
		dest *string
	}{
		{"version", &info.Version},
		{"platform", &info.Platform},
		{"arch", &info.Arch},
		{"sha256", &info.SHA256},
	} {
		raw, ok := members[field.name]
		if !ok {
			return nil, fmt.Errorf(`update file: "generic.%s" is missing`, field.name)
		}
		if err := json.Unmarshal(raw, field.dest); err != nil {
			return nil, fmt.Errorf(`update file: "generic.%s" is not a string`, field.name)
		}
		if *field.dest == "" {
			return nil, fmt.Errorf(`update file: "generic.%s" is empty`, field.name)
		}
	}

	if _, err := parseVersion(info.Version); err != nil {
		return nil, fmt.Errorf(`update file: "generic.version": %w`, err)
	}
	if !isSHA256Hex(info.SHA256) {
		return nil, errors.New(`update file: "generic.sha256" is not 64 lowercase hex characters`)
	}
	return info, nil
}

func isSHA256Hex(s string) bool {
	sum, err := hex.DecodeString(s)
	return err == nil && len(sum) == sha256.Size && s == strings.ToLower(s)
}

// parseObject returns the members of a JSON object, each value byte for byte as
// it appears in the data.
//
// Member names are matched exactly and the last of repeated names is used, as
// JSON.parse of JavaScript does: the reader of the verified data must see what
// was checked here. (Decoding into a struct would match names in any case.)
func parseObject(data []byte) (map[string]json.RawMessage, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return nil, fmt.Errorf("not a valid JSON object: %w", err)
	}
	if members == nil { // JSON 'null'
		return nil, errors.New("not a valid JSON object")
	}
	return members, nil
}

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
	"crypto/rsa"
	"crypto/x509"
	"embed"
	"encoding/pem"
	"errors"
	"fmt"
)

// The public keys of the update-signing keys.
//
//go:embed keys/rsa-1-public.pem keys/ed25519-1-public.pem
var keyFiles embed.FS

// An update file must be signed by all of these keys.
// The ID of a key is the name of its signature in the "signatures" of an update file.
var trustedKeyIDs = []string{"rsa-1", "ed25519-1"}

type trustedKey struct {
	id  string
	key crypto.PublicKey // *rsa.PublicKey or ed25519.PublicKey
}

func trustedKeys() ([]trustedKey, error) {
	keys := make([]trustedKey, 0, len(trustedKeyIDs))
	for _, id := range trustedKeyIDs {
		pemData, err := keyFiles.ReadFile("keys/" + id + "-public.pem")
		if err != nil {
			return nil, fmt.Errorf("trusted key '%s': %w", id, err)
		}
		key, err := parsePublicKey(pemData)
		if err != nil {
			return nil, fmt.Errorf("trusted key '%s': %w", id, err)
		}
		keys = append(keys, trustedKey{id: id, key: key})
	}
	return keys, nil
}

func parsePublicKey(pemData []byte) (crypto.PublicKey, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, errors.New("not a PEM file")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	switch key.(type) {
	case *rsa.PublicKey, ed25519.PublicKey:
		return key, nil
	}
	return nil, fmt.Errorf("unsupported key type %T", key)
}

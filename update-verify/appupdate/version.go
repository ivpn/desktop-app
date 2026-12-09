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
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// parseVersion parses a version: numbers separated by dots ("3.17.0").
func parseVersion(version string) ([]uint64, error) {
	if version == "" {
		return nil, errors.New("version is empty")
	}

	parts := strings.Split(version, ".")
	numbers := make([]uint64, 0, len(parts))
	for _, part := range parts {
		// Only digits: a clear error for anything else (ParseUint below then only fails on overflow)
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return nil, fmt.Errorf("'%s' is not a version (numbers separated by dots)", version)
		}
		number, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("'%s' is not a version: %w", version, err)
		}
		numbers = append(numbers, number)
	}
	return numbers, nil
}

// compareVersions returns -1, 0 or 1 if version a is older than, equal to or newer than version b.
// Missing parts count as 0: "3.17" is equal to "3.17.0".
func compareVersions(a, b string) (int, error) {
	numbersA, err := parseVersion(a)
	if err != nil {
		return 0, err
	}
	numbersB, err := parseVersion(b)
	if err != nil {
		return 0, err
	}

	for len(numbersA) < len(numbersB) {
		numbersA = append(numbersA, 0)
	}
	for len(numbersB) < len(numbersA) {
		numbersB = append(numbersB, 0)
	}
	return slices.Compare(numbersA, numbersB), nil
}

//go:build linux && amd64

/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package io_uring

import "testing"

func TestValidateRingLayoutRejectsInvalidGeometry(t *testing.T) {
	params := ioUringParams{sqEntries: 256, cqEntries: 256}
	if !validateRingLayout(params) {
		t.Fatal("valid layout rejected")
	}
	params.sqOff.array = 1 << 31
	if validateRingLayout(params) {
		t.Fatal("oversized sq offset accepted")
	}
	params.sqOff.array = 0
	params.cqOff.cqes = 1 << 31
	if validateRingLayout(params) {
		t.Fatal("oversized cq offset accepted")
	}
	params.cqOff.cqes = 0
	params.cqEntries = 0
	if validateRingLayout(params) {
		t.Fatal("zero entry count accepted")
	}
}

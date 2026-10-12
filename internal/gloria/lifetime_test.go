/*
* Copyright (c) 2026 forgezero-cli
*
* This program is free software: you can redistribute it and/or modify
* it under the terms of the GNU General Public License as published by
* the Free Software Foundation, either version 3 of the License, or
* (at your option) any later version.
*
* This program is distributed in the hope that it will be useful,
* but WITHOUT ANY WARRANTY; without even the implied warranty of
* MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
* GNU General Public License for more details.
*
* You should have received a copy of the GNU General Public License
* along with this program. If not, see <https://www.gnu.org/licenses/>.
 */

package gloria

import (
	"strings"
	"testing"
)

func TestReturningStackAddressIsRejected(t *testing.T) {
	for _, source := range []string{
		`fn main() -> ptr<u64> {
    let value: u64 = 7
    let address: ptr<u64> = addr_of(value)
    return address
}`,
		`fn main() -> ptr<u64> {
    let value: u64 = 7
    let address: ptr<u64> = addr_of(value)
    let copied: ptr<u64> = address
    return copied
}`,
	} {
		if _, err := Emit(source); err == nil || !strings.Contains(err.Error(), "cannot return pointer to stack local 'value'") {
			t.Fatalf("stack pointer return = %v, want lifetime diagnostic", err)
		}
	}
}

func TestFiberCannotCapturePointerToStackLocal(t *testing.T) {
	for _, source := range []string{
		`fn main() {
	let value: u64 = 7
	let address: ptr<u64> = addr_of(value)
	fiber {
		let captured: ptr<u64> = address
		yield
	}
	yield
	return 0
	}`,
		`fn main() {
    let value: u64 = 7
    fiber {
        let captured: ptr<u64> = addr_of(value)
        yield
    }
    yield
    return 0
}`,
	} {
		if _, err := Emit(source); err == nil || !strings.Contains(err.Error(), "cannot capture pointer to stack local 'value' in fiber") {
			t.Fatalf("fiber stack-pointer capture = %v, want lifetime diagnostic", err)
		}
	}
}

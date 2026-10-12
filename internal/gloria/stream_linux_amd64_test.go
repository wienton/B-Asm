//go:build linux && amd64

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
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestVectorReadFromSocketDirectly(t *testing.T) {
	sockets, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal("create socket pair: " + err.Error())
	}
	defer syscall.Close(sockets[0])
	defer syscall.Close(sockets[1])
	if _, err := syscall.Write(sockets[1], []byte("data")); err != nil {
		t.Fatal("write socket payload: " + err.Error())
	}
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate stream test file")
	}
	collectionModule := filepath.Join(filepath.Dir(currentFile), "collections.glo")
	source := `/*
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
module "` + collectionModule + `"
fn main() -> u64 {
    let vector: ptr<Vector<u8>> = vector_new()
	vector.read_from(` + strconv.Itoa(sockets[0]) + `, 4)
    return vector.get(2)
}`
	input := filepath.Join(t.TempDir(), "stream.glo")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal("write stream fixture: " + err.Error())
	}
	code, err := EmitFile(input)
	if err != nil {
		t.Fatal("compile direct stream fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 't' {
		t.Fatalf("direct stream byte = %d, want %d", result, 't')
	}
}

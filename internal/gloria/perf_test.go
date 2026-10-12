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
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestNativeHotPathsDoNotAllocateGoHeap(t *testing.T) {
	fixtures := []struct {
		name string
		code []byte
		want uint64
	}{
		{name: "map operations", code: mustEmitFile(t, "collections_hashmap_smoke.glo"), want: 450},
		{name: "arena map creation", code: mustEmitFile(t, "collections_pool_smoke.glo"), want: 10000},
		{name: "fiber switches", code: mustEmitFile(t, "test_fiber_storage.glo"), want: 52},
		{name: "nested while loops", code: mustEmitFile(t, "test_nested_while.glo"), want: 6},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			if result := utils.ExecRawRet(fixture.code); result != fixture.want {
				t.Fatalf("native result = %d, want %d", result, fixture.want)
			}
			allocations := testing.AllocsPerRun(10, func() {
				if result := utils.ExecRawRet(fixture.code); result != fixture.want {
					panic("native result changed during allocation measurement")
				}
			})
			if allocations != 0 {
				t.Fatalf("Go heap allocations per native run = %g, want 0", allocations)
			}
		})
	}
}

func BenchmarkGloriaArenaMapCreation(b *testing.B) {
	code, err := EmitFile("collections_pool_smoke.glo")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ReportMetric(0, "mmap/10k-maps")
	for b.Loop() {
		utils.ExecRawRet(code)
	}
}

func BenchmarkGloriaFiberCreationAndReuse(b *testing.B) {
	code, err := EmitFile("test_fiber_reuse.glo")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ReportMetric(2, "mmap/10k-fibers")
	for b.Loop() {
		utils.ExecRawRet(code)
	}
}

func BenchmarkGloriaFoldedAndRuntimeArithmetic(b *testing.B) {
	folded, err := Emit(`fn main() -> u64 { return 7 * 6 + 11 }`)
	if err != nil {
		b.Fatal(err)
	}
	runtime, err := Emit(`fn main() -> u64 {
	let input: ptr<u8> = "x"
	unsafe {
		let value: u8 = peek(input)
		let wide: u64 = value as u64
		return wide * 6 + 11
	}
}`)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("folded", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			utils.ExecRawRet(folded)
		}
	})
	b.Run("runtime", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			utils.ExecRawRet(runtime)
		}
	})
}

func mustEmitFile(t *testing.T, path string) []byte {
	t.Helper()
	code, err := EmitFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func mustEmitSource(t *testing.T, source string) []byte {
	t.Helper()
	code, err := Emit(source)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

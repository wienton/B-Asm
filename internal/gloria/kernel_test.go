//go:build linux
// +build linux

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
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
	"golang.org/x/sys/unix"
)

func TestKernelPokeAndPeek(t *testing.T) {
	src, err := os.ReadFile("test_kernel.glo")
	if err != nil {
		t.Fatal("read test_kernel.glo: " + err.Error())
	}

	pageSize := os.Getpagesize()

	fd, err := unix.MemfdCreate("forgezero", unix.MFD_CLOEXEC|unix.MFD_EXEC)
	if err != nil {
		t.Fatal("memfd_create: " + err.Error())
	}
	defer unix.Close(fd)
	if err := unix.Ftruncate(fd, int64(pageSize)); err != nil {
		t.Fatal("ftruncate: " + err.Error())
	}
	execArea, err := unix.Mmap(fd, 0, pageSize,
		unix.PROT_READ|unix.PROT_WRITE,
		unix.MAP_SHARED)
	if err != nil {
		t.Fatal("mmap exec: " + err.Error())
	}
	defer func() {
		if err := unix.Munmap(execArea); err != nil {
			t.Fatal("failed to munmap: " + err.Error())
		}
	}()

	dataArea, err := unix.Mmap(-1, 0, pageSize,
		unix.PROT_READ|unix.PROT_WRITE,
		unix.MAP_ANON|unix.MAP_PRIVATE|0x40) // 0x40 = MAP_32BIT
	if err != nil {
		t.Fatal("mmap data: " + err.Error())
	}
	defer func() {
		if err := unix.Munmap(dataArea); err != nil {
			t.Fatal("failed to munmap: " + err.Error())
		}
	}()

	videoMemAddr := &dataArea[0]
	*(*uint16)(unsafe.Pointer(videoMemAddr)) = 1234
	*(*uint16)(unsafe.Pointer(&dataArea[2])) = 0x0F41

	addrStr := strconv.Itoa(int(uintptr(unsafe.Pointer(videoMemAddr))))
	program := strings.Replace(string(src), "753664", addrStr, 1)

	machineCode, err := Emit(program)
	if err != nil {
		t.Fatal("compile error: " + err.Error())
	}
	copy(execArea, machineCode)

	if err := unix.Mprotect(execArea, unix.PROT_READ|unix.PROT_EXEC); err != nil {
		t.Fatal("mprotect execArea: " + err.Error())
	}

	ret := utils.ExecRawRet(machineCode)
	if ret != 3865 {
		t.Errorf("expected 3865, got %d", ret)
	}
}

func TestKernelSyscall(t *testing.T) {
	src, err := os.ReadFile("test_syscall.glo")
	if err != nil {
		t.Fatal("read test_syscall.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_syscall: " + err.Error())
	}
	if pid := utils.ExecRawRet(code); pid <= 0 {
		t.Fatalf("getpid syscall returned invalid pid %d", pid)
	}
}

func TestKernelSystemVABI(t *testing.T) {
	src, err := os.ReadFile("test_abi.glo")
	if err != nil {
		t.Fatal("read test_abi.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_abi: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 6 {
		t.Fatalf("sixth System V argument = %d, want 6", result)
	}
}

func TestKernelRawBlock(t *testing.T) {
	src, err := os.ReadFile("test_raw.glo")
	if err != nil {
		t.Fatal("read test_raw.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_raw: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 7 {
		t.Fatalf("raw block program returned %d, want 7", result)
	}
}

func TestKernelConst(t *testing.T) {
	src, err := os.ReadFile("test_const.glo")
	if err != nil {
		t.Fatal("read test_const.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_const: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 84 {
		t.Fatalf("constant expression returned %d, want 84", result)
	}
}

func TestKernelElse(t *testing.T) {
	src, err := os.ReadFile("test_else.glo")
	if err != nil {
		t.Fatal("read test_else.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_else: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 44 {
		t.Fatalf("if/else program returned %d, want 44", result)
	}
}

func TestKernelPinnedRegister(t *testing.T) {
	src, err := os.ReadFile("test_register.glo")
	if err != nil {
		t.Fatal("read test_register.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_register: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("pinned register value = %d, want 42", result)
	}
}

func TestKernelPinnedRAX(t *testing.T) {
	src, err := os.ReadFile("test_register_rax.glo")
	if err != nil {
		t.Fatal("read test_register_rax.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_register_rax: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 7 {
		t.Fatalf("pinned rax value = %d, want 7", result)
	}
}

func TestKernelAssociatedFunction(t *testing.T) {
	src, err := os.ReadFile("test_method.glo")
	if err != nil {
		t.Fatal("read test_method.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_method: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 7 {
		t.Fatalf("associated function returned %d, want 7", result)
	}
}

func TestKernelStaticString(t *testing.T) {
	src, err := os.ReadFile("test_string.glo")
	if err != nil {
		t.Fatal("read test_string.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_string: " + err.Error())
	}
	if copies := bytes.Count(code, []byte("HELLO")); copies != 1 {
		t.Fatalf("static string pool contains %d copies, want 1", copies)
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("string demo exit status = %d, want 0", result)
	}
}

func TestKernelModuleImport(t *testing.T) {
	code, err := EmitFile("test_module_main.glo")
	if err != nil {
		t.Fatal("compile module imports: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 41 {
		t.Fatalf("imported library result = %d, want 41", result)
	}
}

func TestKernelFileIOPipeline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file-io.txt")
	copyPath := filepath.Join(t.TempDir(), "file-io-copy.txt")
	emptyPath := filepath.Join(t.TempDir(), "empty.txt")
	emptyCopyPath := filepath.Join(t.TempDir(), "empty-copy.txt")
	modulePath, err := filepath.Abs("sys_file.glo")
	if err != nil {
		t.Fatal(err)
	}
	source := "module " + strconv.Quote(modulePath) + "\n" + "fn main() {\n" +
		"file.open(" + strconv.Quote(path) + ", \"w\")\n" +
		"    >>\n" +
		"    .write(\"hello\")\n" +
		"    |? halt(10)\n" +
		"let data = file.open(" + strconv.Quote(path) + ", \"r\") >> .read_all() |? halt(11)\n" +
		"file.open(" + strconv.Quote(copyPath) + ", \"w\") >> .write(data) |? halt(12)\n" +
		"file.open(" + strconv.Quote(emptyPath) + ", \"w\") |? halt(14)\n" +
		"let empty = file.open(" + strconv.Quote(emptyPath) + ", \"r\") >> .read_all() |? halt(15)\n" +
		"file.open(" + strconv.Quote(emptyCopyPath) + ", \"w\") >> .write(empty) |? halt(16)\n" +
		"unsafe { let first: u8 = peek(data) return first }\n" +
		"}"
	mainPath := filepath.Join(t.TempDir(), "main.glo")
	if err := os.WriteFile(mainPath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	code, err := EmitFile(mainPath)
	if err != nil {
		t.Fatal("compile file I/O pipeline: " + err.Error())
	}
	if !bytes.Contains(code, []byte{0x0F, 0x8C}) {
		t.Fatal("file I/O error path is missing the signed JL branch")
	}
	if result := utils.ExecRawRet(code); result != 'h' {
		t.Fatalf("mapped file first byte = %d, want %d", result, 'h')
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("read written file: " + err.Error())
	}
	if string(contents) != "hello" {
		t.Fatalf("written file = %q, want %q", contents, "hello")
	}
	copied, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal("read copied file: " + err.Error())
	}
	if string(copied) != "hello" {
		t.Fatalf("copied file = %q, want %q", copied, "hello")
	}
	emptyCopy, err := os.ReadFile(emptyCopyPath)
	if err != nil {
		t.Fatal("read empty copied file: " + err.Error())
	}
	if len(emptyCopy) != 0 {
		t.Fatalf("empty copied file has %d bytes, want 0", len(emptyCopy))
	}
}

func TestKernelFileIOWriteMapped(t *testing.T) {
	inputPath := filepath.Join(t.TempDir(), "mapped-input.txt")
	outputPath := filepath.Join(t.TempDir(), "mapped-output.txt")
	if err := os.WriteFile(inputPath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := "fn main() {\n" +
		"let data = file.open(" + strconv.Quote(inputPath) + ", \"r\") >> .read_all()\n" +
		"file.open(" + strconv.Quote(outputPath) + ", \"w\") >> .write(data)\n" +
		"return 0\n}"
	code, err := Emit(source)
	if err != nil {
		t.Fatal("compile mapped write: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("mapped write returned %d, want 0", result)
	}
	contents, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "hello" {
		t.Fatalf("mapped write contents = %q, want hello", contents)
	}
}

func TestKernelFileIOWriteEmptyMapping(t *testing.T) {
	inputPath := filepath.Join(t.TempDir(), "empty-input.txt")
	outputPath := filepath.Join(t.TempDir(), "empty-output.txt")
	if err := os.WriteFile(inputPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	source := "fn main() {\n" +
		"let data = file.open(" + strconv.Quote(inputPath) + ", \"r\") >> .read_all()\n" +
		"file.open(" + strconv.Quote(outputPath) + ", \"w\") >> .write(data)\n" +
		"return 0\n}"
	code, err := Emit(source)
	if err != nil {
		t.Fatal("compile empty mapped write: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("empty mapped write returned %d, want 0", result)
	}
	contents, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(contents) != 0 {
		t.Fatalf("empty mapped write produced %d bytes, want 0", len(contents))
	}
}

func TestKernelFileIOErrorBranch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.txt")
	source := "fn main() {\n" +
		"file.open(" + strconv.Quote(path) + ", \"r\") |? print(\"missing\\n\")\n" +
		"return 0\n}"
	code, err := Emit(source)
	if err != nil {
		t.Fatal("compile file I/O error handler: " + err.Error())
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal("create stdout pipe: " + err.Error())
	}
	stdout := int(os.Stdout.Fd())
	saved, err := syscall.Dup(stdout)
	if err != nil {
		t.Fatal("duplicate stdout: " + err.Error())
	}
	if err := unix.Dup2(int(writer.Fd()), stdout); err != nil {
		_ = syscall.Close(saved)
		t.Fatal("redirect stdout: " + err.Error())
	}
	outputChannel := make(chan string, 1)
	go func() {
		var output bytes.Buffer
		_, _ = io.Copy(&output, reader)
		outputChannel <- output.String()
	}()
	result := utils.ExecRawRet(code)
	_ = writer.Close()
	_ = unix.Dup2(saved, stdout)
	_ = syscall.Close(saved)
	output := <-outputChannel
	_ = reader.Close()
	if result != 0 {
		t.Fatalf("handled file error returned %d, want 0", result)
	}
	if output != "missing\n" {
		t.Fatalf("file error output = %q, want %q", output, "missing\n")
	}
}

func TestKernelFileIOReadFallback(t *testing.T) {
	code, err := Emit(`fn main() {
	let data = file.open("/proc/self/status", "r") >> .read_all() |? print("read-failed\n")
	if data == null {
		return 13
	}
	unsafe {
		let first: u8 = peek(data)
		return first
	}
}`)
	if err != nil {
		t.Fatal("compile procfs read fallback: " + err.Error())
	}
	if first := utils.ExecRawRet(code); first != 'N' {
		t.Fatalf("procfs first byte = %d, want %d", first, 'N')
	}
}

func TestGloriaExampleProject(t *testing.T) {
	outputPath := "/tmp/forgezero-gloria-smoke.txt"
	_ = os.Remove(outputPath)
	defer os.Remove(outputPath)
	code, err := EmitFile("../../examples/gloria/main.glo")
	if err != nil {
		t.Fatal("compile Gloria example project: " + err.Error())
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal("create stdout pipe: " + err.Error())
	}
	stdout := int(os.Stdout.Fd())
	saved, err := syscall.Dup(stdout)
	if err != nil {
		t.Fatal("duplicate stdout: " + err.Error())
	}
	if err := unix.Dup2(int(writer.Fd()), stdout); err != nil {
		_ = syscall.Close(saved)
		t.Fatal("redirect stdout: " + err.Error())
	}
	outputChannel := make(chan string, 1)
	go func() {
		var output bytes.Buffer
		_, _ = io.Copy(&output, reader)
		outputChannel <- output.String()
	}()
	result := utils.ExecRawRet(code)
	_ = writer.Close()
	_ = unix.Dup2(saved, stdout)
	_ = syscall.Close(saved)
	output := <-outputChannel
	_ = reader.Close()
	if result != 0 {
		t.Fatalf("example project exit status = %d, want 0", result)
	}
	wantOutput := "ForgeZero Gloria smoke\nstep 0\nstep 1\nstep 2\nloop passed\nenum status 0\nfile first byte check complete\n"
	if output != wantOutput {
		t.Fatalf("example project stdout = %q, want %q", output, wantOutput)
	}
	contents, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal("read example output file: " + err.Error())
	}
	if string(contents) != "Gloria I/O\n" {
		t.Fatalf("example output file = %q, want %q", contents, "Gloria I/O\n")
	}
}

func TestKernelRepeatLoop(t *testing.T) {
	code, err := Emit(`fn main() {
    let sum: u64 = 0
    repeat 4 as index {
		sum += index
        print(index)
    }
    return sum
}`)
	if err != nil {
		t.Fatal("compile repeat loop: " + err.Error())
	}
	if !bytes.Contains(code, []byte{0x48, 0xFF, 0xCB}) || !bytes.Contains(code, []byte{0x0F, 0x85}) {
		t.Fatal("repeat loop is missing DEC RBX/JNZ code")
	}
	if result := utils.ExecRawRet(code); result != 6 {
		t.Fatalf("repeat loop index sum = %d, want 6", result)
	}
	zeroCode, err := Emit(`fn main() {
    let sum: u64 = 0
    repeat 0 {
        sum += 1
    }
    return sum
}`)
	if err != nil {
		t.Fatal("compile zero-bound repeat: " + err.Error())
	}
	if result := utils.ExecRawRet(zeroCode); result != 0 {
		t.Fatalf("zero-bound repeat result = %d, want 0", result)
	}
}

func TestKernelNestedStructLayout(t *testing.T) {
	code, err := Emit(`struct Inner { tag: u8, value: u16 }
struct Outer { prefix: u8, inner: Inner, address: ptr<u8> }
fn main() {
		   let size = sizeof(Outer)
		   return size
}`)
	if err != nil {
		t.Fatal("compile nested C-compatible structs: " + err.Error())
	}
	if size := utils.ExecRawRet(code); size != 16 {
		t.Fatalf("nested struct size = %d, want 16", size)
	}
}

func TestKernelStructValueABI(t *testing.T) {
	code, err := EmitFile("test_struct_passing.glo")
	if err != nil {
		t.Fatal("compile AgentStatus value passing: " + err.Error())
	}
	if !bytes.Contains(code, []byte{0x48, 0x8D, 0xBD}) {
		t.Fatal("large struct call did not emit an sret destination address")
	}
	if !bytes.Contains(code, []byte{0xF3, 0x0F, 0x10}) || !bytes.Contains(code, []byte{0xF3, 0x0F, 0x11}) {
		t.Fatal("f32 ABI path did not emit XMM load and store instructions")
	}
	if result := utils.ExecRawRet(code); result != 2121 {
		t.Fatalf("aggregate value round trips = %d, want 2121", result)
	}
}

func TestKernelFixedPointerType(t *testing.T) {
	code, err := Emit(`fn main() {
			let screen: fixed_ptr<0xb8000> = 0xb8000
			return screen
}`)
	if err != nil {
		t.Fatal("compile fixed pointer: " + err.Error())
	}
	if !bytes.Contains(code, []byte{0x48, 0xB8, 0x00, 0x80, 0x0B, 0x00, 0x00, 0x00}) {
		t.Fatal("fixed pointer address was not emitted as the requested immediate")
	}
}

func TestKernelTypedEnum(t *testing.T) {
	code, err := Emit(`enum HeaderFlag: u8 { Valid = 1, Writable = 2, Final }
fn main() {
    let flag: HeaderFlag = HeaderFlag.Final
    let size = sizeof(HeaderFlag)
    return size + flag
}`)
	if err != nil {
		t.Fatal("compile typed enum: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 4 {
		t.Fatalf("typed enum result = %d, want 4", result)
	}
}

func TestKernelFunctionPointer(t *testing.T) {
	code, err := Emit(`fn increment(value: u64) {
    return value + 1
}
fn main() {
    let callback: fn_ptr<u64 -> u64> = &increment
    return callback(41)
}`)
	if err != nil {
		t.Fatal("compile function pointer: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("indirect function call result = %d, want 42", result)
	}
	if _, err := Emit(`fn increment(value: u64) { return value + 1 }
fn main() {
    let callback: fn_ptr<u8 -> u8> = &increment
    return 0
}`); err == nil {
		t.Fatal("function pointer accepted an incompatible signature")
	}
}

func TestKernelVisibilityBlocks(t *testing.T) {
	src, err := os.ReadFile("test_visibility.glo")
	if err != nil {
		t.Fatal("read test_visibility.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_visibility: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 7 {
		t.Fatalf("visibility-block program returned %d, want 7", result)
	}
}

func TestKernelInlineFunction(t *testing.T) {
	src, err := os.ReadFile("test_inline.glo")
	if err != nil {
		t.Fatal("read test_inline.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_inline: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("inlined function returned %d, want 42", result)
	}
}

func TestKernelAutoInlineFunction(t *testing.T) {
	code, err := Emit(`fn increment(value: u64) {
    return value + 1
}
fn main() {
    return increment(41)
}`)
	if err != nil {
		t.Fatal("compile auto-inline function: " + err.Error())
	}
	if bytes.Contains(code, []byte{0xE8}) {
		t.Fatal("simple pure function emitted a CALL instruction")
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("auto-inlined result = %d, want 42", result)
	}
}

func TestKernelGlobalConstant(t *testing.T) {
	src, err := os.ReadFile("test_global_const.glo")
	if err != nil {
		t.Fatal("read test_global_const.glo: " + err.Error())
	}
	code, err := Emit(string(src))
	if err != nil {
		t.Fatal("compile test_global_const: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("global constant expression returned %d, want 42", result)
	}
}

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
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
	"golang.org/x/sys/unix"
)

func compilePortConfiguredSource(t *testing.T, name string, port uint16) []byte {
	t.Helper()
	path, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	loader := moduleLoader{visiting: make(map[string]bool), loaded: make(map[string]bool)}
	source, err := loader.load(path, path)
	if err != nil {
		t.Fatal(err)
	}
	networkPort := port<<8 | port>>8
	source = strings.Replace(source, "36895", strconv.FormatUint(uint64(networkPort), 10), 1)
	code, err := Emit(source)
	if err != nil {
		t.Fatalf("compile %s: %v", name, err)
	}
	return code
}

func TestGloriaEchoServerClient(t *testing.T) {
	reservation, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(reservation.Addr().(*net.TCPAddr).Port)
	_ = reservation.Close()
	serverCode := compilePortConfiguredSource(t, "server.glo", port)
	clientCode := compilePortConfiguredSource(t, "client.glo", port)
	command, serverOutput := startStandaloneServer(t, serverCode)
	t.Cleanup(func() {
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_, _ = command.Process.Wait()
		}
	})
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
	var probe net.Conn
	for attempts := 0; attempts < 100; attempts++ {
		probe, err = net.Dial("tcp", address)
		if err == nil {
			break
		}
		runtime.Gosched()
	}
	if err != nil {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
		t.Fatal("echo server did not start: " + err.Error())
	}
	_ = probe.Close()
	const expected = "GET /echo HTTP/1.1\nHost: localhost\n\n"
	want := uint64(len("GET /echo HTTP/1.1") + len("Host: localhost"))
	result, output := runRawCaptureStdout(t, clientCode)
	if result != want {
		t.Fatalf("echoed line bytes = %d, want %d for request %q; response=%q server output=%q", result, want, expected, output, serverOutput.String())
	}
	if output != expected {
		t.Fatalf("echoed response = %q, want %q", output, expected)
	}
	_ = command.Process.Kill()
	_ = command.Wait()
}

func runRawCaptureStdout(t *testing.T, code []byte) (uint64, string) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := int(os.Stdout.Fd())
	saved, err := syscall.Dup(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Dup2(int(writer.Fd()), stdout); err != nil {
		t.Fatal(err)
	}
	outputChannel := make(chan string, 1)
	go func() {
		var output strings.Builder
		_, _ = io.Copy(&output, reader)
		outputChannel <- output.String()
	}()
	result := utils.ExecRawRet(code)
	_ = writer.Close()
	_ = unix.Dup2(saved, stdout)
	_ = syscall.Close(saved)
	output := <-outputChannel
	_ = reader.Close()
	return result, output
}

func TestGloriaEchoServerSIGINT(t *testing.T) {
	reservation, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(reservation.Addr().(*net.TCPAddr).Port)
	_ = reservation.Close()
	code := compilePortConfiguredSource(t, "server.glo", port)
	command, output := startStandaloneServer(t, code)
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
	var probe net.Conn
	for attempts := 0; attempts < 100; attempts++ {
		probe, err = net.DialTimeout("tcp", address, 20*time.Millisecond)
		if err == nil {
			break
		}
		runtime.Gosched()
	}
	if err != nil {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
		t.Fatal("standalone server did not start: " + err.Error())
	}
	_ = probe.Close()
	if err := command.Process.Signal(os.Interrupt); err != nil {
		t.Fatal("send SIGINT: " + err.Error())
	}
	wait := make(chan error, 1)
	go func() { wait <- command.Wait() }()
	select {
	case err := <-wait:
		if err != nil {
			t.Fatalf("server exit after SIGINT: %v, output=%q", err, output.String())
		}
	case <-time.After(2 * time.Second):
		_ = command.Process.Kill()
		<-wait
		t.Fatalf("server did not exit after SIGINT, output=%q", output.String())
	}
	if !strings.Contains(output.String(), "shutting down") {
		t.Fatalf("SIGINT shutdown message missing: %q", output.String())
	}
}

func startStandaloneServer(t *testing.T, code []byte) (*exec.Cmd, *strings.Builder) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gloria-server.bin")
	image, err := WrapLinuxAMD64ELF(code)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, image, 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(path)
	var output strings.Builder
	command.Stdout = &output
	command.Stderr = &output
	if err := command.Start(); err != nil {
		t.Fatal("start standalone server: " + err.Error())
	}
	return command, &output
}

func TestGloriaServerClientSourcesExist(t *testing.T) {
	for _, path := range []string{"server.glo", "client.glo"} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestGloriaFileDescriptorPipeline(t *testing.T) {
	code, err := EmitFile("file_fd_smoke.glo")
	if err != nil {
		t.Fatal("compile file descriptor pipeline: " + err.Error())
	}
	result, output := runRawCaptureStdout(t, code)
	if result != 0 || output != "fd-ok" {
		t.Fatalf("descriptor write status = %d, output=%q, want 0 and %q", result, output, "fd-ok")
	}
}

func TestGloriaFunctionPointerPoke(t *testing.T) {
	code, err := Emit(`fn handler(signal: u64) { return signal }
fn main() {
    let action: ptr<u64> = syscall(9, 0, 4096, 3, 34, 0, 0)
    let callback: fn_ptr<u64 -> u64> = &handler
    unsafe {
        poke(action, callback)
        let loaded: u64 = peek(action)
        return loaded
    }
}`)
	if err != nil {
		t.Fatal("compile handler pointer test: " + err.Error())
	}
	if address := utils.ExecRawRet(code); address == 0 {
		t.Fatal("stored handler pointer is null")
	}
}

func TestGloriaVectorExtendFiber(t *testing.T) {
	code, err := EmitFile("collections_extend_fiber_smoke.glo")
	if err != nil {
		t.Fatal("compile vector fiber extension: " + err.Error())
	}
	result, output := runRawCaptureStdout(t, code)
	if result != 'c' || output != "before\nafter\n99" {
		t.Fatalf("fiber vector extend result = %d, output=%q, want %d and %q", result, output, 'c', "before\nafter\n99")
	}
}

func TestGloriaFiberFileDescriptorRead(t *testing.T) {
	_, err := Emit(`fn main() {
	let descriptor: u64 = 0
	let data: ptr<u8> = 1
	fiber {
		data = file.fd(descriptor) >> .read_all()
	}
	return 0
}`)
	if err != nil {
		t.Fatal("compile fiber descriptor read: " + err.Error())
	}
}

func TestGloriaFiberFileDescriptorEchoLoop(t *testing.T) {
	_, err := Emit(`fn main() {
	let descriptor: u64 = 0
	let data: ptr<u8> = 1
	fiber {
		data = file.fd(descriptor) >> .read_all()
		for line in data until "\n" {
			file.fd(descriptor) >> .write(line)
			file.fd(descriptor) >> .write("\n")
		}
	}
	return 0
}`)
	if err != nil {
		t.Fatal("compile fiber descriptor echo loop: " + err.Error())
	}
}

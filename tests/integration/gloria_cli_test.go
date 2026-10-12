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

package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGloriaCLIProductionRuntime(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Gloria standalone executables currently target Linux AMD64")
	}
	repository, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cliPath := filepath.Join(t.TempDir(), "fz")
	buildCLI := exec.CommandContext(ctx, "go", "build", "-o", cliPath, "./cmd/fz")
	buildCLI.Dir = repository
	if output, err := buildCLI.CombinedOutput(); err != nil {
		t.Fatalf("build fz: %v\n%s", err, output)
	}

	gloriaSource := filepath.Join(repository, "internal", "gloria")
	fixtureRoot := filepath.Join(t.TempDir(), "gloria")
	if err := copyGloriaSources(gloriaSource, fixtureRoot); err != nil {
		t.Fatal(err)
	}
	port, err := reserveGloriaPort()
	if err != nil {
		t.Fatal(err)
	}
	networkPort := port<<8 | port>>8
	for _, sourceName := range []string{"server.glo", "client.glo"} {
		path := filepath.Join(fixtureRoot, sourceName)
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		source = []byte(strings.Replace(string(source), "36895", strconv.Itoa(int(networkPort)), 1))
		if err := os.WriteFile(path, source, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	serverBinary := filepath.Join(t.TempDir(), "gloria-server")
	clientBinary := filepath.Join(t.TempDir(), "gloria-client")
	arithmeticBinary := filepath.Join(t.TempDir(), "gloria-arithmetic")
	compileGloriaCLI(t, ctx, cliPath, filepath.Join(fixtureRoot, "server.glo"), serverBinary)
	compileGloriaCLI(t, ctx, cliPath, filepath.Join(fixtureRoot, "client.glo"), clientBinary)
	compileGloriaCLI(t, ctx, cliPath, filepath.Join(fixtureRoot, "test_arithmetic.glo"), arithmeticBinary)

	arithmetic := exec.CommandContext(ctx, arithmeticBinary)
	if err := arithmetic.Run(); err == nil {
		t.Fatal("arithmetic fixture exited 0, want 4")
	} else {
		var exitError *exec.ExitError
		if !errors.As(err, &exitError) || exitError.ExitCode() != 4 {
			t.Fatalf("arithmetic fixture exit = %v, want status 4", err)
		}
	}

	server := exec.CommandContext(ctx, serverBinary)
	var serverOutput bytes.Buffer
	server.Stdout = &serverOutput
	server.Stderr = &serverOutput
	if err := server.Start(); err != nil {
		t.Fatal("start Gloria server: " + err.Error())
	}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Wait() }()
	defer func() {
		if server.ProcessState == nil {
			_ = server.Process.Kill()
			<-serverDone
		}
	}()
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
	if err := waitForGloriaServer(ctx, address); err != nil {
		t.Fatalf("wait for Gloria server: %v; output=%q", err, serverOutput.String())
	}

	const expectedOutput = "GET /echo HTTP/1.1\nHost: localhost\n\n"
	const clients = 8
	var clientsGroup sync.WaitGroup
	clientErrors := make(chan error, clients)
	for range clients {
		clientsGroup.Add(1)
		go func() {
			defer clientsGroup.Done()
			command := exec.CommandContext(ctx, clientBinary)
			var output bytes.Buffer
			command.Stdout = &output
			command.Stderr = &output
			err := command.Run()
			var exitError *exec.ExitError
			if !errors.As(err, &exitError) || exitError.ExitCode() != 33 {
				clientErrors <- fmt.Errorf("client exit = %v, output=%q", err, output.String())
				return
			}
			if output.String() != expectedOutput {
				clientErrors <- fmt.Errorf("client output = %q, want %q", output.String(), expectedOutput)
			}
		}()
	}
	clientsGroup.Wait()
	close(clientErrors)
	for err := range clientErrors {
		t.Error(err)
	}

	telemetryRoot := filepath.Join(t.TempDir(), "telemetry")
	if err := copyGloriaSources(gloriaSource, filepath.Join(telemetryRoot, "internal", "gloria")); err != nil {
		t.Fatal(err)
	}
	telemetryPort, err := reserveGloriaPort()
	if err != nil {
		t.Fatal(err)
	}
	telemetryNetworkPort := telemetryPort<<8 | telemetryPort>>8
	telemetrySources := make([]string, 0, 2)
	for _, name := range []string{"telemetry_server", "telemetry_agent"} {
		sourcePath := filepath.Join(repository, "cmd", name, "main.glo")
		destination := filepath.Join(telemetryRoot, "cmd", name, "main.glo")
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			t.Fatal(err)
		}
		source, err := os.ReadFile(sourcePath)
		if err != nil {
			t.Fatal(err)
		}
		source = []byte(strings.Replace(string(source), "37151", strconv.Itoa(int(telemetryNetworkPort)), 1))
		if err := os.WriteFile(destination, source, 0o600); err != nil {
			t.Fatal(err)
		}
		telemetrySources = append(telemetrySources, destination)
	}
	telemetryServerBinary := filepath.Join(t.TempDir(), "telemetry-server")
	telemetryAgentBinary := filepath.Join(t.TempDir(), "telemetry-agent")
	fastAgentBinary := filepath.Join(t.TempDir(), "telemetry-agent-fast")
	invalidSocketBinary := filepath.Join(t.TempDir(), "invalid-socket")
	compileGloriaCLI(t, ctx, cliPath, telemetrySources[0], telemetryServerBinary)
	compileGloriaCLI(t, ctx, cliPath, telemetrySources[1], telemetryAgentBinary)
	fastSource, err := os.ReadFile(telemetrySources[1])
	if err != nil {
		t.Fatal(err)
	}
	fastSourceText := string(fastSource)
	if !strings.Contains(fastSourceText, "let interval: u64 = 5") {
		t.Fatal("telemetry agent report interval source changed unexpectedly")
	}
	fastSourceText = strings.Replace(fastSourceText, "let interval: u64 = 5", "let interval: u64 = 0", 1)
	fastAgentPath := filepath.Join(filepath.Dir(telemetrySources[1]), "main_fast.glo")
	if err := os.WriteFile(fastAgentPath, []byte(fastSourceText), 0o600); err != nil {
		t.Fatal(err)
	}
	compileGloriaCLI(t, ctx, cliPath, fastAgentPath, fastAgentBinary)
	invalidSocketSource := filepath.Join(telemetryRoot, "cmd", "telemetry_agent", "invalid_socket.glo")
	if err := os.WriteFile(invalidSocketSource, []byte(`module "../../internal/gloria/std/protocol.glo"
fn main() {
    let packet: ptr<u8> = 1
    unsafe {
        let read_count: u64 = protocol_read_exact(999999, packet, 8)
        let write_count: u64 = protocol_write_all(999999, packet, 8)
        return read_count + write_count
    }
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	compileGloriaCLI(t, ctx, cliPath, invalidSocketSource, invalidSocketBinary)
	if err := exec.CommandContext(ctx, invalidSocketBinary).Run(); err != nil {
		t.Fatalf("invalid-socket protocol helper crashed or failed: %v", err)
	}
	telemetryServer := exec.CommandContext(ctx, telemetryServerBinary)
	stdout, err := telemetryServer.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := telemetryServer.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := telemetryServer.Start(); err != nil {
		t.Fatal("start telemetry server: " + err.Error())
	}
	telemetryServerDone := make(chan error, 1)
	go func() { telemetryServerDone <- telemetryServer.Wait() }()
	var telemetryOutput strings.Builder
	var telemetryOutputMu sync.Mutex
	serverReady := make(chan struct{})
	serverScanErrors := make(chan error, 2)
	var serverReadyOnce sync.Once
	var serverStreams sync.WaitGroup
	for _, stream := range []io.Reader{stdout, stderr} {
		serverStreams.Add(1)
		go func(stream io.Reader) {
			defer serverStreams.Done()
			scanner := bufio.NewScanner(stream)
			for scanner.Scan() {
				line := scanner.Text()
				telemetryOutputMu.Lock()
				telemetryOutput.WriteString(line)
				telemetryOutput.WriteByte('\n')
				telemetryOutputMu.Unlock()
				if strings.Contains(line, "telemetry server listening") {
					serverReadyOnce.Do(func() { close(serverReady) })
				}
			}
			if err := scanner.Err(); err != nil {
				serverScanErrors <- err
			}
		}(stream)
	}
	defer func() {
		if telemetryServer.ProcessState == nil {
			_ = telemetryServer.Process.Kill()
			<-telemetryServerDone
		}
	}()
	readyTimeout := time.NewTimer(5 * time.Second)
	defer readyTimeout.Stop()
	select {
	case <-serverReady:
	case <-readyTimeout.C:
		t.Fatal("telemetry server did not report readiness")
	case <-ctx.Done():
		t.Fatalf("wait for telemetry server: %v", ctx.Err())
	}
	telemetryAddress := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(telemetryPort)))
	malformed, err := net.DialTimeout("tcp", telemetryAddress, time.Second)
	if err != nil {
		t.Fatal("connect malformed-packet client: " + err.Error())
	}
	if _, err := malformed.Write([]byte{1, 2, 3}); err != nil {
		t.Fatal("send malformed packet: " + err.Error())
	}
	if err := malformed.Close(); err != nil {
		t.Fatal("close malformed-packet client: " + err.Error())
	}
	for run := 0; run < 2; run++ {
		agent := exec.CommandContext(ctx, telemetryAgentBinary)
		var agentOutput bytes.Buffer
		agent.Stdout = &agentOutput
		agent.Stderr = &agentOutput
		err := agent.Run()
		var exitError *exec.ExitError
		if !errors.As(err, &exitError) || exitError.ExitCode() != 42 {
			t.Fatalf("telemetry agent exit = %v, output=%q", err, agentOutput.String())
		}
		if strings.Contains(agentOutput.String(), "socket write failed") {
			t.Fatalf("telemetry agent reported socket write failure: %q", agentOutput.String())
		}
	}
	const concurrentAgents = 100
	var agentsGroup sync.WaitGroup
	agentErrors := make(chan error, concurrentAgents)
	for range concurrentAgents {
		agentsGroup.Add(1)
		go func() {
			defer agentsGroup.Done()
			agent := exec.CommandContext(ctx, fastAgentBinary)
			output, err := agent.CombinedOutput()
			var exitError *exec.ExitError
			if !errors.As(err, &exitError) || exitError.ExitCode() != 42 {
				agentErrors <- fmt.Errorf("concurrent telemetry agent exit = %v, output=%q", err, output)
			}
		}()
	}
	agentsGroup.Wait()
	close(agentErrors)
	for err := range agentErrors {
		t.Error(err)
	}
	if err := telemetryServer.Process.Kill(); err != nil {
		t.Fatal("stop telemetry server: " + err.Error())
	}
	_ = <-telemetryServerDone
	serverStreams.Wait()
	close(serverScanErrors)
	for err := range serverScanErrors {
		t.Errorf("read telemetry server output: %v", err)
	}
	telemetryOutputMu.Lock()
	telemetryServerOutput := telemetryOutput.String()
	telemetryOutputMu.Unlock()
	if strings.Contains(telemetryServerOutput, "socket write failed") || strings.Contains(telemetryServerOutput, "socket read failed") {
		t.Fatalf("telemetry server reported socket errors: %q", telemetryServerOutput)
	}
	failedAgent := exec.CommandContext(ctx, telemetryAgentBinary)
	failedOutput, failedRunErr := failedAgent.CombinedOutput()
	var failedExit *exec.ExitError
	if !errors.As(failedRunErr, &failedExit) || failedExit.ExitCode() != 1 {
		t.Fatalf("agent without server exit = %v, want status 1; output=%q", failedRunErr, failedOutput)
	}
	if len(failedOutput) != 0 {
		t.Fatalf("agent without server emitted unexpected output: %q", failedOutput)
	}
}

func compileGloriaCLI(t *testing.T, ctx context.Context, cliPath, source, output string) {
	t.Helper()
	command := exec.CommandContext(ctx, cliPath, "-gloria", source, "-out", output)
	if combined, err := command.CombinedOutput(); err != nil {
		t.Fatalf("fz -gloria %s: %v\n%s", source, err, combined)
	}
}

func copyGloriaSources(sourceRoot, targetRoot string) error {
	return filepath.WalkDir(sourceRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".glo" {
			return nil
		}
		relative, err := filepath.Rel(sourceRoot, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(targetRoot, relative)
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o600)
	})
}

func reserveGloriaPort() (uint16, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return uint16(listener.Addr().(*net.TCPAddr).Port), nil
}

func waitForGloriaServer(ctx context.Context, address string) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		connection, err := net.DialTimeout("tcp", address, 25*time.Millisecond)
		if err == nil {
			return connection.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

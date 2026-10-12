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

package buildcmd

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestTelemetryStandalonePingAck(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", "..", ".."))
	serverSource := filepath.Join(repoRoot, "cmd", "telemetry_server", "main.glo")
	agentSource := filepath.Join(repoRoot, "cmd", "telemetry_agent", "main.glo")
	serverBinary := filepath.Join(t.TempDir(), "telemetry_server")
	agentBinary := filepath.Join(t.TempDir(), "telemetry_agent")
	if _, err := ProcessGloria(serverSource, serverBinary); err != nil {
		t.Fatal("build telemetry server: " + err.Error())
	}
	if _, err := ProcessGloria(agentSource, agentBinary); err != nil {
		t.Fatal("build telemetry agent: " + err.Error())
	}

	server := exec.Command(serverBinary)
	stdout, err := server.StdoutPipe()
	if err != nil {
		t.Fatal("server stdout pipe: " + err.Error())
	}
	stderr, err := server.StderrPipe()
	if err != nil {
		t.Fatal("server stderr pipe: " + err.Error())
	}
	if err := server.Start(); err != nil {
		t.Fatal("start telemetry server: " + err.Error())
	}
	var serverOutput bytes.Buffer
	var serverOutputMu sync.Mutex
	var outputReaders sync.WaitGroup
	scanErrors := make(chan error, 2)
	serverReady := make(chan struct{})
	var readyOnce sync.Once
	for _, stream := range []io.Reader{stdout, stderr} {
		outputReaders.Add(1)
		go func(stream io.Reader) {
			defer outputReaders.Done()
			scanner := bufio.NewScanner(stream)
			for scanner.Scan() {
				line := scanner.Text()
				serverOutputMu.Lock()
				serverOutput.WriteString(line)
				serverOutput.WriteByte('\n')
				serverOutputMu.Unlock()
				if strings.Contains(line, "telemetry server listening") {
					readyOnce.Do(func() { close(serverReady) })
				}
			}
			if err := scanner.Err(); err != nil {
				scanErrors <- err
			}
		}(stream)
	}
	defer func() {
		if server.ProcessState == nil {
			_ = server.Process.Kill()
			_ = server.Wait()
		}
	}()
	select {
	case <-serverReady:
	case <-time.After(5 * time.Second):
		t.Fatal("telemetry server did not report readiness")
	}

	for clientIndex := 0; clientIndex < 2; clientIndex++ {
		agent := exec.Command(agentBinary)
		var agentOutput bytes.Buffer
		agent.Stdout = &agentOutput
		var agentError bytes.Buffer
		agent.Stderr = &agentError
		if err := agent.Run(); err != nil {
			var exitError *exec.ExitError
			if !errors.As(err, &exitError) || exitError.ExitCode() != 42 {
				serverAlive := server.Process.Signal(syscall.Signal(0)) == nil
				serverOutputMu.Lock()
				output := serverOutput.String()
				serverOutputMu.Unlock()
				t.Fatalf("telemetry agent run error = %v, want ACK exit status 42; server alive=%t; server output=%q; agent stderr=%q", err, serverAlive, output, agentError.String())
			}
		} else {
			t.Fatal("telemetry agent exited 0, want ACK exit status 42")
		}
	}
	if err := server.Process.Kill(); err != nil {
		t.Fatal("stop telemetry server: " + err.Error())
	}
	_ = server.Wait()
	outputReaders.Wait()
	close(scanErrors)
	for err := range scanErrors {
		t.Errorf("read telemetry server output: %v", err)
	}
	serverOutputMu.Lock()
	output := append([]byte(nil), serverOutput.Bytes()...)
	serverOutputMu.Unlock()
	if bytes.Count(output, []byte("Telemetry received: 8388608")) != 4 {
		t.Fatalf("server output %q does not contain all telemetry payloads", output)
	}
	if bytes.Count(output, []byte("Ping ACK sent: 9")) != 2 {
		t.Fatalf("server output %q does not contain both ping acknowledgments", output)
	}
	if bytes.Count(output, []byte("GET_STATUS sent: 10")) != 2 {
		t.Fatalf("server output %q does not contain both GET_STATUS commands", output)
	}
	if bytes.Count(output, []byte("Header: 28 raw 28 sequence 1 direct 1")) != 4 {
		t.Fatalf("server output %q does not contain correctly decoded headers", output)
	}
}

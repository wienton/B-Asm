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
	"os/exec"
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestArenaRegionViolationExitsBeforeAccess(t *testing.T) {
	if os.Getenv("FZ_ARENA_REGION_CHILD") == "1" {
		fixture := "test_arena.glo"
		mode := os.Getenv("FZ_ARENA_REGION_MODE")
		if mode == "valid" {
			fixture = "test_arena_valid.glo"
		} else if mode == "vector" {
			fixture = "test_arena_vector.glo"
		}
		code, err := EmitFile(fixture)
		if err != nil {
			t.Fatal("compile arena region fixture: " + err.Error())
		}
		os.Exit(int(utils.ExecRawRet(code)))
	}
	command := exec.Command(os.Args[0], "-test.run=^TestArenaRegionViolationExitsBeforeAccess$")
	command.Env = append(os.Environ(), "FZ_ARENA_REGION_CHILD=1", "FZ_ARENA_REGION_MODE=invalid")
	err := command.Run()
	exitError, ok := err.(*exec.ExitError)
	if !ok || exitError.ExitCode() != 101 {
		t.Fatalf("region violation result = %v, want exit status 101", err)
	}
}

func TestArenaRegionRejectsVectorOutsideRegion(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestArenaRegionViolationExitsBeforeAccess$")
	command.Env = append(os.Environ(), "FZ_ARENA_REGION_CHILD=1", "FZ_ARENA_REGION_MODE=vector")
	err := command.Run()
	exitError, ok := err.(*exec.ExitError)
	if !ok || exitError.ExitCode() != 101 {
		t.Fatalf("out-of-region Vector access result = %v, want exit status 101", err)
	}
}

func TestArenaRegionAllowsVectorAccess(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestArenaRegionViolationExitsBeforeAccess$")
	command.Env = append(os.Environ(), "FZ_ARENA_REGION_CHILD=1", "FZ_ARENA_REGION_MODE=valid")
	output, err := command.CombinedOutput()
	exitError, ok := err.(*exec.ExitError)
	if !ok || exitError.ExitCode() != 77 {
		t.Fatalf("in-region vector access result = %v, output=%s, want return value 77", err, output)
	}
}

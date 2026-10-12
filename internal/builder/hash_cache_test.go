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

package builder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHashCacheRoundTrip(t *testing.T) {
	cacheDir := t.TempDir()
	want := map[string]hashCacheEntry{
		"src/a.c": {hash: [32]byte{1, 2, 3}, size: 42, modTime: 123456789},
		"src/b.c": {hash: [32]byte{9, 8, 7}, size: 84, modTime: 987654321},
	}
	if err := saveHashCache(cacheDir, want); err != nil {
		t.Fatal(err)
	}
	got, err := loadHashCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("loaded %d entries, want %d", len(got), len(want))
	}
	for path, expected := range want {
		if got[path] != expected {
			t.Fatalf("entry %q = %#v, want %#v", path, got[path], expected)
		}
	}
}

func TestLinkStateRequiresMatchingInputsAndOutput(t *testing.T) {
	cacheDir := t.TempDir()
	output := filepath.Join(cacheDir, "app")
	if err := os.WriteFile(output, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	object := filepath.Join(cacheDir, "main.o")
	if err := os.WriteFile(object, []byte("object"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(cacheDir, "dep.a")
	if err := os.WriteFile(archive, []byte("archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	objects := []string{object}
	archives := []string{archive}
	entries := map[string]hashCacheEntry{"src/main.c": {hash: [32]byte{1}, context: [32]byte{2}}}
	fingerprint, valid := linkStateFingerprint(entries, objects, archives, nil, output, false, false, false, false, "c", "executable", "")
	if !valid {
		t.Fatal("existing object file rejected")
	}
	if err := saveLinkState(cacheDir, output, fingerprint); err != nil {
		t.Fatal(err)
	}
	if !linkStateMatches(cacheDir, output, fingerprint) {
		t.Fatal("matching link state was rejected")
	}
	entries["src/main.c"] = hashCacheEntry{hash: [32]byte{3}, context: [32]byte{2}}
	changed, valid := linkStateFingerprint(entries, objects, archives, nil, output, false, false, false, false, "c", "executable", "")
	if !valid {
		t.Fatal("existing object file rejected")
	}
	if linkStateMatches(cacheDir, output, changed) {
		t.Fatal("changed source fingerprint was accepted")
	}
	if err := os.WriteFile(output, []byte("changed binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if linkStateMatches(cacheDir, output, fingerprint) {
		t.Fatal("modified output was accepted")
	}
	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}
	if _, valid := linkStateFingerprint(entries, objects, archives, nil, output, false, false, false, false, "c", "executable", ""); valid {
		t.Fatal("missing object was accepted")
	}
}

func TestLinkStateMarkersAreIsolatedPerOutput(t *testing.T) {
	cacheDir := t.TempDir()
	first := filepath.Join(t.TempDir(), "first.a")
	second := filepath.Join(t.TempDir(), "second.a")
	for _, output := range []string{first, second} {
		if err := os.WriteFile(output, []byte("archive"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var firstFingerprint, secondFingerprint [32]byte
	firstFingerprint[0] = 1
	secondFingerprint[0] = 2
	if err := saveLinkState(cacheDir, first, firstFingerprint); err != nil {
		t.Fatal(err)
	}
	if err := saveLinkState(cacheDir, second, secondFingerprint); err != nil {
		t.Fatal(err)
	}
	if !linkStateMatches(cacheDir, first, firstFingerprint) || !linkStateMatches(cacheDir, second, secondFingerprint) {
		t.Fatal("one output overwrote another output's state marker")
	}
}

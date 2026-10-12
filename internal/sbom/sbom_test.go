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

package sbom

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/config"
)

func TestGenerateSBOMWithVendorComponents(t *testing.T) {
	tmp := t.TempDir()
	vendorDir := filepath.Join(tmp, "vendor")
	if err := os.MkdirAll(filepath.Join(vendorDir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vendorDir, "pkg", "README.md"), []byte("package content"), 0o644); err != nil {
		t.Fatal(err)
	}
	sbomDoc, err := Generate(tmp, "vendor", "2.2.0 NEXUS", &config.Config{}, "x86_64-linux-gnu")
	if err != nil {
		t.Fatal(err)
	}
	if sbomDoc.BomFormat != "CycloneDX" {
		t.Fatalf("expected CycloneDX bomFormat, got %s", sbomDoc.BomFormat)
	}
	if len(sbomDoc.Components) != 1 {
		t.Fatalf("expected 1 vendor component, got %d", len(sbomDoc.Components))
	}
	if sbomDoc.Components[0].Name != "pkg" {
		t.Fatalf("expected pkg component, got %s", sbomDoc.Components[0].Name)
	}
	if sbomDoc.Metadata.Component.Name != "fz" {
		t.Fatalf("expected metadata component fz, got %s", sbomDoc.Metadata.Component.Name)
	}
}

func TestMarshalSBOMProducesJSON(t *testing.T) {
	sbomDoc := &SBOM{
		BomFormat:   "CycloneDX",
		SpecVersion: "1.4",
		Version:     1,
		Metadata:    Metadata{Component: Component{Name: "fz", Version: "2.2.0"}},
	}
	data, err := Marshal(sbomDoc)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("expected non-empty JSON output")
	}
	if string(data) == "" {
		t.Fatal("expected valid JSON string")
	}
}

func TestGenerateSBOMIncludesSourceBB64(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "main.c")
	if err := os.WriteFile(source, []byte("int main(void) { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Generate(root, "vendor", "1", nil, "x86_64-linux-gnu")
	if err != nil {
		t.Fatal(err)
	}
	for _, component := range doc.Components {
		if component.Name != "main.c" {
			continue
		}
		if len(component.Hashes) != 2 || component.Hashes[0].Algorithm != "BB64" || component.Hashes[0].Content == "" || component.Hashes[1].Algorithm != "BLAKE3" || component.Hashes[1].Content == "" {
			t.Fatalf("source component hash = %+v", component.Hashes)
		}
		return
	}
	t.Fatal("source file missing from SBOM")
}

func TestGenerateSBOMVendorSymlinkInsideRoot(t *testing.T) {
	tmp := t.TempDir()
	vendorDir := filepath.Join(tmp, "vendor")
	if err := os.MkdirAll(vendorDir, 0o755); err != nil {
		t.Fatal(err)
	}

	realDir := filepath.Join(tmp, "real", "libreal")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "README.md"), []byte("real lib"), 0o644); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(vendorDir, "libreal_link")
	if err := os.Symlink(realDir, linkPath); err != nil {
		t.Fatal(err)
	}

	sbomDoc, err := Generate(tmp, "vendor", "2.2.0 NEXUS", &config.Config{}, "x86_64-linux-gnu")
	if err != nil {
		t.Fatal(err)
	}
	if len(sbomDoc.Components) != 1 {
		t.Fatalf("expected 1 vendor component, got %d", len(sbomDoc.Components))
	}
	if sbomDoc.Components[0].Name != "libreal_link" {
		t.Fatalf("expected libreal_link component, got %s", sbomDoc.Components[0].Name)
	}
}

func TestGenerateSBOMVendorSymlinkOutsideRootSkipsSilently(t *testing.T) {
	tmp := t.TempDir()
	vendorDir := filepath.Join(tmp, "vendor")
	if err := os.MkdirAll(vendorDir, 0o755); err != nil {
		t.Fatal(err)
	}

	outside := filepath.Join(t.TempDir(), "outside", "libout")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "README.md"), []byte("outside lib"), 0o644); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(vendorDir, "libout_link")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Fatal(err)
	}

	oldStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w

	sbomDoc, genErr := Generate(tmp, "vendor", "2.2.0 NEXUS", &config.Config{}, "x86_64-linux-gnu")
	_ = w.Close()
	os.Stderr = oldStderr
	if genErr != nil {
		t.Fatalf("generate: %v", genErr)
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}

	out := buf.String()
	if out != "" {
		t.Fatalf("external symlink emitted a warning: %q", out)
	}

	if len(sbomDoc.Components) != 1 {
		t.Fatalf("expected 1 vendor component (symlink entry itself), got %d", len(sbomDoc.Components))
	}
	if sbomDoc.Components[0].Name != "libout_link" {
		t.Fatalf("expected libout_link component, got %s", sbomDoc.Components[0].Name)
	}
	if len(sbomDoc.Components[0].Hashes) != 1 || sbomDoc.Components[0].Hashes[0].Content == "" {
		t.Fatalf("external symlink component has no link hash: %+v", sbomDoc.Components[0].Hashes)
	}
	linkHash := sbomDoc.Components[0].Hashes[0].Content
	if err := os.WriteFile(filepath.Join(outside, "README.md"), []byte("changed outside content"), 0o644); err != nil {
		t.Fatal(err)
	}
	updatedSBOM, err := Generate(tmp, "vendor", "2.2.0 NEXUS", &config.Config{}, "x86_64-linux-gnu")
	if err != nil {
		t.Fatal(err)
	}
	if got := updatedSBOM.Components[0].Hashes[0].Content; got != linkHash {
		t.Fatalf("external target content affected symlink hash: got %q, want %q", got, linkHash)
	}

}

//go:build !aix
// +build !aix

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
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/forgezero-cli/ForgeZero/internal/config"
	"github.com/forgezero-cli/ForgeZero/internal/seal"
	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

type SBOM struct {
	BomFormat   string      `json:"bomFormat"`
	SpecVersion string      `json:"specVersion"`
	Version     int         `json:"version"`
	Metadata    Metadata    `json:"metadata"`
	Components  []Component `json:"components,omitempty"`
}

type Metadata struct {
	Timestamp  string     `json:"timestamp"`
	Tools      []Tool     `json:"tools,omitempty"`
	Component  Component  `json:"component"`
	Properties []Property `json:"properties,omitempty"`
}

type Tool struct {
	Vendor  string `json:"vendor,omitempty"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type Component struct {
	Type       string     `json:"type,omitempty"`
	Name       string     `json:"name"`
	Version    string     `json:"version,omitempty"`
	Hashes     []Hash     `json:"hashes,omitempty"`
	Properties []Property `json:"properties,omitempty"`
}

type Hash struct {
	Algorithm string `json:"alg,omitempty"`
	Content   string `json:"content,omitempty"`
}

type Property struct {
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
}

func Generate(root, vendorDir, buildVersion string, cfg *config.Config, target string) (*SBOM, error) {
	if root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, errors.New("getwd error")
		}
		root = cwd
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, errors.New("abs root error")
	}
	if err := utils.EnsureInsideRoot(rootAbs, rootAbs); err != nil {
		return nil, err
	}
	if vendorDir == "" {
		vendorDir = "vendor"
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	utils.SetExecutionRoot(rootAbs)
	tools := detectToolchainVersions(target)
	components, err := scanVendorComponents(rootAbs, vendorDir)
	if err != nil {
		return nil, err
	}
	sourceComponents, err := scanSourceComponents(rootAbs)
	if err != nil {
		return nil, err
	}
	components = append(components, sourceComponents...)
	metadata := Metadata{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Tools:     tools,
		Component: Component{Type: "application", Name: "fz", Version: buildVersion},
		Properties: []Property{
			{Name: "os", Value: runtime.GOOS},
			{Name: "arch", Value: runtime.GOARCH},
			{Name: "target", Value: target},
			{Name: "vendor_dir", Value: filepath.Clean(vendorDir)},
		},
	}
	if len(cfg.ToolChecksums) > 0 {
		keys := make([]string, 0, len(cfg.ToolChecksums))
		for k := range cfg.ToolChecksums {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, name := range keys {
			metadata.Properties = append(metadata.Properties, Property{
				Name:  "tool.checksum." + name,
				Value: cfg.ToolChecksums[name],
			})
		}
	}
	return &SBOM{
		BomFormat:   "CycloneDX",
		SpecVersion: "1.4",
		Version:     1,
		Metadata:    metadata,
		Components:  components,
	}, nil
}

func scanSourceComponents(root string) ([]Component, error) {
	components := make([]Component, 0)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && (entry.Name() == ".git" || entry.Name() == ".fz_objs" || entry.Name() == ".fz_cache") {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || !isSourceFile(path) {
			return nil
		}
		if err := utils.EnsureInsideRoot(root, path); err != nil {
			return err
		}
		file, err := utils.OpenVerifiedRead(path)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(file)
		closeErr := file.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		digest := utils.HashBB64(data, 0)
		var encoded [8]byte
		for index := range encoded {
			encoded[index] = byte(digest >> (index * 8))
		}
		strongDigest, err := utils.HashDataDigest(data)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		components = append(components, Component{
			Type: "file",
			Name: filepath.ToSlash(relative),
			Hashes: []Hash{
				{Algorithm: "BB64", Content: hex.EncodeToString(encoded[:])},
				{Algorithm: "BLAKE3", Content: hex.EncodeToString(strongDigest[:])},
			},
			Properties: []Property{{Name: "path", Value: filepath.ToSlash(relative)}},
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(components, func(i, j int) bool { return components[i].Name < components[j].Name })
	return components, nil
}

func isSourceFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".c", ".cc", ".cpp", ".cxx", ".h", ".hh", ".hpp", ".hxx", ".m", ".mm", ".s", ".asm", ".fasm", ".inc", ".go", ".rs", ".zig", ".py", ".js", ".jsx", ".ts", ".tsx", ".java", ".kt", ".swift", ".cs", ".php", ".rb", ".sh", ".proto", ".y", ".l":
		return true
	default:
		return false
	}
}

func Marshal(sbom *SBOM) ([]byte, error) {
	return json.MarshalIndent(sbom, "", "  ")
}

func ExportEncryptedSBOM(root, vendorDir, buildVersion string, cfg *config.Config, target string) ([]byte, error) {
	sbomDoc, err := Generate(root, vendorDir, buildVersion, cfg, target)
	if err != nil {
		return nil, err
	}
	plain, err := Marshal(sbomDoc)
	if err != nil {
		return nil, err
	}
	mid, err := seal.MachineID()
	if err != nil || mid == "" {
		mid = "forgezero"
	}
	key := []byte(mid)
	out := make([]byte, len(plain))
	for i := range plain {
		out[i] = plain[i] ^ key[i%len(key)]
	}
	return out, nil
}

func scanVendorComponents(root, vendorDir string) ([]Component, error) {
	rootAbs := filepath.Clean(root)
	vendorPath := filepath.Join(root, vendorDir)
	if err := utils.EnsureInsideRoot(rootAbs, vendorPath); err != nil {
		return nil, errors.New("vendor path error")
	}
	resolvedVendor, err := utils.ResolveSecurePath(vendorPath)
	if err != nil {
		return nil, errors.New("resolve vendor error")
	}
	info, err := utils.StatResolved(resolvedVendor)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, errors.New("stat vendor error")
	}
	if !info.IsDir() {
		return nil, errors.New("vendor path is not a directory")
	}
	entries, err := utils.ReadDirResolved(resolvedVendor)
	if err != nil {
		return nil, errors.New("read vendor error")
	}
	components := make([]Component, 0, len(entries))
	for _, entry := range entries {
		path := filepath.Join(resolvedVendor, entry.Name())
		hash, err := hashVendorEntry(rootAbs, path, entry)
		if err != nil {
			return nil, err
		}
		components = append(components, Component{
			Type:       "library",
			Name:       entry.Name(),
			Hashes:     []Hash{{Algorithm: "BLAKE3", Content: hash}},
			Properties: []Property{{Name: "path", Value: filepath.ToSlash(strings.TrimPrefix(path, rootAbs+string(filepath.Separator)))}},
		})
	}
	sort.Slice(components, func(i, j int) bool { return components[i].Name < components[j].Name })
	return components, nil
}

func hashVendorEntry(rootAbs, path string, entry os.DirEntry) (string, error) {
	info, lerr := utils.LstatPath(path)
	if lerr != nil {
		return "", errors.New("lstat error")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		resolved, rerr := utils.EvalSymlinksPath(path)
		if rerr != nil {
			return "", errors.New("eval symlink error")
		}
		if err := utils.EnsureInsideRoot(rootAbs, resolved); err != nil {
			target, readErr := os.Readlink(path)
			if readErr != nil {
				return "", readErr
			}
			linkDigest, hashErr := utils.HashDataDigest(append([]byte("external-symlink\x00"), target...))
			if hashErr != nil {
				return "", hashErr
			}
			return hex.EncodeToString(linkDigest[:]), nil
		}
		st, serr := utils.StatResolved(resolved)
		if serr != nil {
			return "", errors.New("stat resolved error")
		}
		if st.IsDir() {
			return utils.HashDirWithRoot(rootAbs, resolved)
		}
		return utils.HashFile(resolved)
	}
	if entry.IsDir() {
		return utils.HashDirWithRoot(rootAbs, path)
	}
	return utils.HashFile(path)
}

func detectToolchainVersions(target string) []Tool {
	if target == "" {
		target = "x86_64-linux-gnu"
	}
	candidates := []struct {
		name string
		args []string
	}{
		{name: "gcc", args: []string{"--version"}},
		{name: "clang", args: []string{"--version"}},
		{name: "emcc", args: []string{"--version"}},
		{name: "nasm", args: []string{"-v"}},
		{name: "wasm-ld", args: []string{"--version"}},
	}
	var tools []Tool
	for _, c := range candidates {
		version, ok := queryToolVersion(c.name, c.args...)
		if !ok {
			continue
		}
		tools = append(tools, Tool{Vendor: "GNU", Name: c.name, Version: version})
	}
	if strings.Contains(target, "wasm") || strings.Contains(target, "wasm32") {
		tools = append(tools, Tool{Vendor: "WebAssembly", Name: "wasm-target", Version: target})
	}
	return tools
}

func queryToolVersion(name string, args ...string) (string, bool) {
	if _, err := exec.LookPath(name); err != nil {
		return "", false
	}
	output, err := utils.RunCommandSilent(context.Background(), false, name, args...)
	if err != nil {
		return strings.TrimSpace(output), true
	}
	output = strings.TrimSpace(output)
	if output == "" {
		return "unknown", true
	}
	lines := strings.Split(output, "\n")
	return strings.TrimSpace(lines[0]), true
}

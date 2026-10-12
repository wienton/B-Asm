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
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package builder

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

type hashCacheEntry struct {
	hash    [32]byte
	context [32]byte
	size    int64
	modTime int64
}

const hashCacheMagic = "FZHC3"

const linkStateSize = 48

func linkStatePath(cacheDir, output string) string {
	absolute, err := filepath.Abs(output)
	if err == nil {
		output = filepath.Clean(absolute)
	}
	key := sha256.Sum256([]byte(output))
	return filepath.Join(cacheDir, ".fz-link-state-"+hex.EncodeToString(key[:8]))
}

func linkStateFingerprint(entries map[string]hashCacheEntry, objects, archives, libraries []string, output string, debug, sanitize, strict, noSymbolCheck bool, mode, buildType, linkerFlags string) ([32]byte, bool) {
	hasher := sha256.New()
	paths := make([]string, 0, len(entries))
	outputPath, _ := filepath.Abs(output)
	outputPath = filepath.Clean(outputPath)
	for path := range entries {
		absolute, _ := filepath.Abs(path)
		if filepath.Clean(absolute) != outputPath {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	var length [8]byte
	writeString := func(value string) {
		binary.LittleEndian.PutUint64(length[:], uint64(len(value)))
		_, _ = hasher.Write(length[:])
		_, _ = io.WriteString(hasher, value)
	}
	for _, path := range paths {
		entry := entries[path]
		writeString(path)
		_, _ = hasher.Write(entry.hash[:])
		_, _ = hasher.Write(entry.context[:])
	}
	for _, object := range objects {
		info, err := os.Stat(object)
		if err != nil || !info.Mode().IsRegular() {
			return [32]byte{}, false
		}
		writeString(object)
		binary.LittleEndian.PutUint64(length[:], uint64(info.Size()))
		_, _ = hasher.Write(length[:])
		binary.LittleEndian.PutUint64(length[:], uint64(info.ModTime().UnixNano()))
		_, _ = hasher.Write(length[:])
	}
	for _, archive := range archives {
		info, err := os.Stat(archive)
		if err != nil || !info.Mode().IsRegular() {
			return [32]byte{}, false
		}
		writeString(archive)
		binary.LittleEndian.PutUint64(length[:], uint64(info.Size()))
		_, _ = hasher.Write(length[:])
		binary.LittleEndian.PutUint64(length[:], uint64(info.ModTime().UnixNano()))
		_, _ = hasher.Write(length[:])
	}
	for _, value := range []string{
		output, mode, buildType, linkerFlags,
		strconv.FormatBool(debug), strconv.FormatBool(sanitize),
		strconv.FormatBool(strict), strconv.FormatBool(noSymbolCheck),
	} {
		writeString(value)
	}
	for _, library := range libraries {
		writeString(library)
	}
	var fingerprint [32]byte
	copy(fingerprint[:], hasher.Sum(nil))
	return fingerprint, true
}

func linkStateMatches(cacheDir, output string, fingerprint [32]byte) bool {
	if cacheDir == "" {
		return false
	}
	state, err := os.ReadFile(linkStatePath(cacheDir, output))
	if err != nil || len(state) != linkStateSize || string(state[:32]) != string(fingerprint[:]) {
		return false
	}
	info, err := os.Stat(output)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return int64(binary.LittleEndian.Uint64(state[32:40])) == info.Size() && int64(binary.LittleEndian.Uint64(state[40:48])) == info.ModTime().UnixNano()
}

func saveLinkState(cacheDir, output string, fingerprint [32]byte) error {
	if cacheDir == "" {
		return nil
	}
	info, err := os.Stat(output)
	if err != nil || !info.Mode().IsRegular() {
		if err != nil {
			return err
		}
		return os.ErrInvalid
	}
	state := make([]byte, linkStateSize)
	copy(state, fingerprint[:])
	binary.LittleEndian.PutUint64(state[32:40], uint64(info.Size()))
	binary.LittleEndian.PutUint64(state[40:48], uint64(info.ModTime().UnixNano()))
	path := linkStatePath(cacheDir, output)
	temp := path + ".tmp"
	file, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = file.Write(state); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		_ = os.Remove(temp)
		return err
	}
	if closeErr != nil {
		_ = os.Remove(temp)
		return closeErr
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func loadHashCache(cacheDir string) (map[string]hashCacheEntry, error) {
	if cacheDir == "" {
		return nil, nil
	}
	path := filepath.Join(cacheDir, ".fz-build-hash-cache")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	m := make(map[string]hashCacheEntry)
	header := make([]byte, len(hashCacheMagic))
	if _, err := io.ReadFull(f, header); err != nil {
		return nil, err
	}
	if string(header) != hashCacheMagic {
		return nil, os.ErrInvalid
	}
	var lenBuf [2]byte
	var hashBuf [32]byte
	var metaBuf [48]byte
	for {
		_, err := io.ReadFull(f, lenBuf[:])
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		pathLen := binary.LittleEndian.Uint16(lenBuf[:])
		pathBytes := make([]byte, pathLen)
		if _, err := io.ReadFull(f, pathBytes); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(f, metaBuf[:]); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(f, hashBuf[:]); err != nil {
			return nil, err
		}
		m[string(pathBytes)] = hashCacheEntry{
			hash:    hashBuf,
			context: [32]byte(metaBuf[16:48]),
			size:    int64(binary.LittleEndian.Uint64(metaBuf[:8])),
			modTime: int64(binary.LittleEndian.Uint64(metaBuf[8:16])),
		}
	}
	return m, nil
}

func saveHashCache(cacheDir string, m map[string]hashCacheEntry) error {
	if cacheDir == "" || m == nil {
		return nil
	}
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return err
	}
	path := filepath.Join(cacheDir, ".fz-build-hash-cache")
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}()
	if _, err := f.WriteString(hashCacheMagic); err != nil {
		return err
	}
	var lenBuf [2]byte
	var hashBuf [32]byte
	var metaBuf [48]byte
	for k, v := range m {
		if len(k) > 65535 {
			continue
		}
		binary.LittleEndian.PutUint16(lenBuf[:], uint16(len(k)))
		if _, err := f.Write(lenBuf[:]); err != nil {
			return err
		}
		if _, err := f.Write([]byte(k)); err != nil {
			return err
		}
		binary.LittleEndian.PutUint64(metaBuf[:8], uint64(v.size))
		binary.LittleEndian.PutUint64(metaBuf[8:], uint64(v.modTime))
		copy(metaBuf[16:], v.context[:])
		copy(hashBuf[:], v.hash[:])
		if _, err := f.Write(metaBuf[:]); err != nil {
			return err
		}
		if _, err := f.Write(hashBuf[:]); err != nil {
			return err
		}
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

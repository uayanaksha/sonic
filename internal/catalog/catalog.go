// Package catalog discovers the "categories" (radio stations) exposed by the
// service. A category is a top-level directory of the music volume that contains
// at least one audio file (searched recursively). Both the HTTP server and the
// Liquidsoap config generator depend on this package so they always agree on the
// set of categories and on the mount name each one maps to.
package catalog

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// audioExts is the set of file extensions treated as playable audio.
var audioExts = map[string]bool{
	".mp3": true, ".flac": true, ".m4a": true, ".aac": true,
	".ogg": true, ".oga": true, ".opus": true, ".wav": true, ".wma": true,
}

// Category is one top-level music directory exposed as a radio station.
type Category struct {
	Name  string // exact directory name (may contain spaces / unicode)
	Dir   string // absolute path: <musicDir>/<Name>
	Mount string // ASCII slug used as the Icecast mount and the /<mount> route
}

// Discover scans the top-level entries of musicDir and returns one Category per
// directory that contains at least one audio file. The result is sorted by name
// (case-insensitive) and every Mount is guaranteed unique.
func Discover(musicDir string) ([]Category, error) {
	entries, err := os.ReadDir(musicDir)
	if err != nil {
		return nil, err
	}

	var names []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue // skip hidden entries
		}
		dir := filepath.Join(musicDir, name)
		// os.Stat (not e.IsDir) so symlinked directories are also followed.
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		if HasAudio(dir) {
			names = append(names, name)
		}
	}

	sort.SliceStable(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})

	used := make(map[string]bool, len(names))
	cats := make([]Category, 0, len(names))
	for _, name := range names {
		mount := uniqueMount(name, used)
		used[mount] = true
		cats = append(cats, Category{
			Name:  name,
			Dir:   filepath.Join(musicDir, name),
			Mount: mount,
		})
	}
	return cats, nil
}

// HasAudio reports whether dir contains at least one audio file, searching
// recursively and stopping at the first match. Unreadable sub-trees are skipped.
func HasAudio(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries, keep walking siblings
		}
		if d.IsDir() {
			return nil
		}
		if audioExts[strings.ToLower(filepath.Ext(d.Name()))] {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// MountName converts an arbitrary category name into a deterministic ASCII slug
// safe to use as an Icecast mountpoint and URL path segment: lowercase, only
// [a-z0-9-], with no leading/trailing or repeated dashes. Names that slugify to
// the empty string fall back to a short hash.
func MountName(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "cat-" + shortHash(name)
	}
	return slug
}

// uniqueMount returns MountName(name), appending a short hash suffix if the base
// slug is already taken so every category maps to a distinct mount.
func uniqueMount(name string, used map[string]bool) string {
	base := MountName(name)
	if !used[base] {
		return base
	}
	return base + "-" + shortHash(name)
}

func shortHash(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:6]
}

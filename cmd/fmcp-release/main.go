// Command fmcp-release writes everything a GitHub release carries to a folder:
// the mod zip, one companion archive per platform, SHA256SUMS and the notes.
//
//	go run ./cmd/fmcp-release [-o dist] [-tag v1.2.3]
//
// Run it from the repo root. With -tag it fails unless the tag matches the
// version; a test tag may add a suffix (v1.2.3-rc.1).
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bentonroberts.com/factorio/mcp/internal/release"
)

func main() {
	out := flag.String("o", "dist", "output folder; must be new or empty")
	tag := flag.String("tag", "", "release tag to check against the version")
	flag.Parse()
	if err := run(*out, *tag); err != nil {
		fmt.Fprintln(os.Stderr, "fmcp-release:", err)
		os.Exit(1)
	}
}

func run(out, tag string) error {
	v, err := release.Version(".")
	if err != nil {
		return err
	}
	if base, _, _ := strings.Cut(tag, "-"); tag != "" && base != "v"+v {
		return fmt.Errorf("tag %s does not match version %s", tag, v)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if old, err := os.ReadDir(out); err != nil {
		return err
	} else if len(old) > 0 {
		return fmt.Errorf("%s is not empty", out)
	}
	var sums strings.Builder
	write := func(name string, data []byte, err error) error {
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
		fmt.Printf("%6d KiB  %s\n", len(data)/1024, name)
		return os.WriteFile(filepath.Join(out, name), data, 0o644)
	}
	if err := write(release.ModZip(".")); err != nil {
		return err
	}
	for _, p := range release.Platforms {
		if err := write(release.Bundle(".", p)); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(sums.String()), 0o644); err != nil {
		return err
	}
	notes, err := release.Notes(".")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "NOTES.md"), []byte(notes), 0o644)
}

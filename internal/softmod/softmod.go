// Package softmod injects the factorio_mcp Lua library into a save's scenario
// script, so it travels to clients that have no mods installed.
package softmod

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	factoriomcp "bentonroberts.com/factorio/mcp/mod/factorio_mcp"
)

const (
	beginMark = "\n-- factorio_mcp begin\n"
	endMark   = "-- factorio_mcp end\n"
	block     = beginMark + `require("event_handler").add_lib(require("fmcp.init"))` + "\n" + endMark
)

// ErrNoEventHandler means control.lua is a custom scenario that does not load
// libraries through event_handler; adding one there could break it.
var ErrNoEventHandler = errors.New("control.lua does not use event_handler (freeplay); refusing to inject")

// Inject returns the save with fmcp/*.lua under <root>/fmcp/ and the require
// block appended to <root>/control.lua. Re-injecting replaces both.
func Inject(save []byte) ([]byte, error) {
	files, err := libFiles()
	if err != nil {
		return nil, err
	}
	return rewrite(save, func(ctl string) (string, error) {
		ctl = strip(ctl)
		if !strings.Contains(ctl, "event_handler") && !strings.Contains(ctl, "freeplay/control.lua") {
			return "", ErrNoEventHandler
		}
		return ctl + block, nil
	}, files)
}

// Remove returns the save without the fmcp files and require block.
func Remove(save []byte) ([]byte, error) {
	return rewrite(save, func(ctl string) (string, error) { return strip(ctl), nil }, nil)
}

func strip(ctl string) string {
	i := strings.Index(ctl, beginMark)
	if i < 0 {
		return ctl
	}
	j := strings.Index(ctl[i:], endMark)
	if j < 0 {
		return ctl[:i]
	}
	return ctl[:i] + ctl[i+j+len(endMark):]
}

func libFiles() (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(factoriomcp.Lib, "fmcp", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(factoriomcp.Lib, p)
		out[p] = b
		return err
	})
	return out, err
}

// root finds the save's top folder: the one holding control.lua.
func root(r *zip.Reader) (string, *zip.File, error) {
	for _, f := range r.File {
		dir, name := path.Split(f.Name)
		if name == "control.lua" && strings.Count(dir, "/") == 1 {
			return dir, f, nil
		}
	}
	return "", nil, errors.New("no <root>/control.lua in save")
}

// rewrite copies every entry raw (byte-for-byte), except old <root>/fmcp/
// files (dropped) and control.lua (edited), then appends files in sorted order.
func rewrite(save []byte, edit func(string) (string, error), files map[string][]byte) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(save), int64(len(save)))
	if err != nil {
		return nil, err
	}
	dir, ctlFile, err := root(r)
	if err != nil {
		return nil, err
	}
	ctl, err := readAll(ctlFile)
	if err != nil {
		return nil, err
	}
	newCtl, err := edit(string(ctl))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	w.SetComment(r.Comment)
	for _, f := range r.File {
		switch {
		case strings.HasPrefix(f.Name, dir+"fmcp/"):
		case f == ctlFile:
			if err := add(w, ctlFile.FileHeader, f.Name, []byte(newCtl)); err != nil {
				return nil, err
			}
		default:
			if err := w.Copy(f); err != nil {
				return nil, err
			}
		}
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := add(w, ctlFile.FileHeader, dir+n, files[n]); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// add writes a deflated entry reusing tmpl's timestamps, so output is deterministic.
func add(w *zip.Writer, tmpl zip.FileHeader, name string, body []byte) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: tmpl.Modified,
		ModifiedTime: tmpl.ModifiedTime, ModifiedDate: tmpl.ModifiedDate}
	out, err := w.CreateHeader(h)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	_, err = out.Write(body)
	return err
}

func readAll(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// Status is how a save's soft-mod compares with the embedded library.
type Status string

const (
	Absent   Status = "absent"   // no require block, no fmcp files
	Current  Status = "current"  // block and files match the embedded library
	Outdated Status = "outdated" // injected, but block or files differ
)

// Check compares file contents, not zip bytes: Factorio rewrites the zip
// whenever it saves, so an up-to-date save never matches Inject byte for byte.
func Check(save []byte) (Status, error) {
	r, err := zip.NewReader(bytes.NewReader(save), int64(len(save)))
	if err != nil {
		return "", err
	}
	dir, ctlFile, err := root(r)
	if err != nil {
		return "", err
	}
	ctl, err := readAll(ctlFile)
	if err != nil {
		return "", err
	}
	want, err := libFiles()
	if err != nil {
		return "", err
	}
	have := map[string][]byte{}
	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, dir+"fmcp/") || strings.HasSuffix(f.Name, "/") {
			continue
		}
		b, err := readAll(f)
		if err != nil {
			return "", err
		}
		have[strings.TrimPrefix(f.Name, dir)] = b
	}
	if !strings.Contains(string(ctl), beginMark) && len(have) == 0 {
		return Absent, nil
	}
	if strip(string(ctl))+block != string(ctl) || len(have) != len(want) {
		return Outdated, nil
	}
	for n, b := range want {
		if !bytes.Equal(have[n], b) {
			return Outdated, nil
		}
	}
	return Current, nil
}

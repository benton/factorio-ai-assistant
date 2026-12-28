// Package release packages Factorio AI Assistant for players: the mod zip for the
// Factorio mod portal, and one archive per platform with the companion programs.
package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"bentonroberts.com/factorio/mcp/internal/mcpserver"
)

// Name is the mod's portal name, which also names the archives.
const Name = "factorio-ai-assistant"

// Platforms are the GOOS/GOARCH pairs with a companion archive.
var Platforms = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64", "windows/amd64"}

const modDir = "mod/factorio_mcp"

// file is one archive entry; name is slash-separated and relative to the archive's folder.
type file struct {
	name string
	data []byte
	exec bool
}

// Version returns the release version after checking that every place that
// states it agrees, and that the changelog's newest entry is for it.
func Version(root string) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, modDir, "info.json"))
	if err != nil {
		return "", err
	}
	var info struct{ Name, Version string }
	if err := json.Unmarshal(b, &info); err != nil {
		return "", fmt.Errorf("info.json: %w", err)
	}
	if info.Name != Name {
		return "", fmt.Errorf("info.json name is %q, want %q", info.Name, Name)
	}
	if info.Version != mcpserver.Version {
		return "", fmt.Errorf("info.json is %s but factorio-mcp is %s", info.Version, mcpserver.Version)
	}
	log, err := os.ReadFile(filepath.Join(root, modDir, "changelog.txt"))
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile(`(?m)^Version: (\S+)$`).FindSubmatch(log)
	if m == nil || string(m[1]) != info.Version {
		return "", fmt.Errorf("changelog.txt must start with an entry for %s", info.Version)
	}
	return info.Version, nil
}

// ModZip builds the zip the mod portal and the game's mods folder take.
func ModZip(root string) (name string, data []byte, err error) {
	v, err := Version(root)
	if err != nil {
		return "", nil, err
	}
	files, err := collect(root, map[string]string{
		modDir + "/info.json":     "info.json",
		modDir + "/control.lua":   "control.lua",
		modDir + "/changelog.txt": "changelog.txt",
		modDir + "/thumbnail.png": "thumbnail.png",
		modDir + "/README.md":     "README.md",
		"LICENSE":                 "LICENSE",
	})
	if err != nil {
		return "", nil, err
	}
	lua, err := filepath.Glob(filepath.Join(root, modDir, "fmcp", "*.lua"))
	if err != nil {
		return "", nil, err
	}
	for _, p := range lua {
		b, err := os.ReadFile(p)
		if err != nil {
			return "", nil, err
		}
		files = append(files, file{name: "fmcp/" + filepath.Base(p), data: b})
	}
	dir := Name + "_" + v
	data, err = zipFiles(dir, files)
	return dir + ".zip", data, err
}

// Bundle cross-compiles the companion programs for platform (GOOS/GOARCH) and
// archives them with the bot's configuration, the guides and the licences.
func Bundle(root, platform string) (name string, data []byte, err error) {
	v, err := Version(root)
	if err != nil {
		return "", nil, err
	}
	goos, goarch, _ := strings.Cut(platform, "/")
	files, err := collect(root, map[string]string{
		"docs/getting-started.md":                 "GETTING-STARTED.md",
		"docs/configuration.md":                   "docs/configuration.md",
		"docs/deployment.md":                      "docs/deployment.md",
		"LICENSE":                                 "LICENSE",
		"deploy/claude/bot/.mcp.json":             "bot/.mcp.json",
		"deploy/claude/bot/.claude/settings.json": "bot/.claude/settings.json",
		"deploy/claude/bot-prompt.md":             "bot/bot-prompt.md",
		"deploy/claude/bot.env.example":           "bot/bot.env.example",
	})
	if err != nil {
		return "", nil, err
	}
	if goos != "windows" {
		b, err := os.ReadFile(filepath.Join(root, "deploy/local/start-bot.sh"))
		if err != nil {
			return "", nil, err
		}
		files = append(files, file{name: "start-bot.sh", data: b, exec: true})
	}
	third, err := thirdParty(root)
	if err != nil {
		return "", nil, err
	}
	files = append(files, file{name: "THIRD-PARTY-LICENSES.txt", data: third})

	tmp, err := os.MkdirTemp("", "fmcp-release")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(tmp)
	for _, prog := range []string{"factorio-mcp", "fmcp-softmod"} {
		bin := prog
		if goos == "windows" {
			bin += ".exe"
		}
		out := filepath.Join(tmp, bin)
		cmd := exec.Command("go", "build", "-mod=vendor", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", out, "./cmd/"+prog)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
		if msg, err := cmd.CombinedOutput(); err != nil {
			return "", nil, fmt.Errorf("build %s for %s: %w\n%s", prog, platform, err, msg)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			return "", nil, err
		}
		files = append(files, file{name: bin, data: b, exec: true})
	}

	osName := goos
	if goos == "darwin" {
		osName = "macos"
	}
	dir := fmt.Sprintf("%s_%s_%s_%s", Name, v, osName, goarch)
	if goos == "windows" {
		data, err = zipFiles(dir, files)
		return dir + ".zip", data, err
	}
	data, err = tarFiles(dir, files)
	return dir + ".tar.gz", data, err
}

// Notes returns the changelog entry for the current version as release notes.
func Notes(root string) (string, error) {
	if _, err := Version(root); err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(root, modDir, "changelog.txt"))
	if err != nil {
		return "", err
	}
	entry := strings.Split(string(b), strings.Repeat("-", 99)+"\n")[1]
	var out strings.Builder
	for _, l := range strings.Split(strings.TrimSpace(entry), "\n")[1:] {
		switch {
		case strings.HasPrefix(l, "    "):
			out.WriteString(l[4:] + "\n")
		case strings.HasPrefix(l, "  "):
			out.WriteString("\n### " + strings.TrimSuffix(l[2:], ":") + "\n\n")
		}
	}
	return strings.TrimSpace(out.String()) + "\n", nil
}

func collect(root string, paths map[string]string) ([]file, error) {
	var files []file
	for src, name := range paths {
		b, err := os.ReadFile(filepath.Join(root, src))
		if err != nil {
			return nil, err
		}
		files = append(files, file{name: name, data: b})
	}
	return files, nil
}

// thirdParty joins the licences of everything compiled into the programs: the
// vendored modules and the Go runtime and standard library.
func thirdParty(root string) ([]byte, error) {
	var out bytes.Buffer
	add := func(title, p string) error {
		b, err := os.ReadFile(p)
		if err == nil {
			fmt.Fprintf(&out, "%s\n%s\n\n%s\n\n", title, strings.Repeat("=", len(title)), bytes.TrimSpace(b))
		}
		return err
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, err
	}
	lic := filepath.Join(strings.TrimSpace(string(goroot)), "LICENSE")
	if _, err := os.Stat(lic); err != nil { // Homebrew keeps it one level up
		lic = filepath.Join(strings.TrimSpace(string(goroot)), "..", "LICENSE")
	}
	if err := add("Go", lic); err != nil {
		return nil, err
	}
	vendor := filepath.Join(root, "vendor")
	err = filepath.WalkDir(vendor, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !regexp.MustCompile(`^(LICEN[CS]E|COPYING|NOTICE)`).MatchString(d.Name()) {
			return err
		}
		rel, err := filepath.Rel(vendor, filepath.Dir(p))
		if err != nil {
			return err
		}
		return add(filepath.ToSlash(rel), p)
	})
	return out.Bytes(), err
}

func zipFiles(dir string, files []file) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	now := time.Now()
	for _, f := range sorted(files) {
		h := &zip.FileHeader{Name: path.Join(dir, f.name), Method: zip.Deflate, Modified: now}
		h.SetMode(mode(f))
		e, err := w.CreateHeader(h)
		if err != nil {
			return nil, err
		}
		if _, err := e.Write(f.data); err != nil {
			return nil, err
		}
	}
	err := w.Close()
	return buf.Bytes(), err
}

func tarFiles(dir string, files []file) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	now := time.Now()
	for _, f := range sorted(files) {
		h := &tar.Header{Name: path.Join(dir, f.name), Size: int64(len(f.data)), Mode: int64(mode(f)), ModTime: now, Typeflag: tar.TypeReg}
		if err := w.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	err := gz.Close()
	return buf.Bytes(), err
}

func mode(f file) fs.FileMode {
	if f.exec {
		return 0o755
	}
	return 0o644
}

func sorted(files []file) []file {
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	return files
}

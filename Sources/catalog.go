package main

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

const public = "公共目录"
const shared = "共享库"

var folders = map[string]string{
	"Pi": ".pi/agent/skills", "OMP": ".omp/agent/skills", "Codex": ".codex/skills",
	"Grok": ".grok/skills", "Claude Code": ".claude/skills", "Gemini CLI": ".gemini/skills",
	"OpenCode": ".config/opencode/skills", public: ".agents/skills", shared: ".prompt-switch/skills",
}
var locations = []string{shared, "Pi", "OMP", "Codex", "Grok", "Claude Code", "Gemini CLI", "OpenCode", public}

type library struct{ home string }

func (l library) data(path ...string) string {
	return filepath.Join(l.home, ".prompt-switch", filepath.Join(path...))
}
func (l library) entry(place, name string) string { return filepath.Join(l.home, folders[place], name) }
func (l library) record(name string) string       { return l.data("skill-state", name+".json") }

type state struct {
	Enabled   []string
	Originals map[string]string // Location to the first backup directory, relative to skill-backups.
	GitHubURL string            `json:",omitempty"`
	Installed string            `json:",omitempty"`
}
type item struct {
	Name    string   `json:"name"`
	Managed bool     `json:"managed"`
	Sources []string `json:"sources"`
	Enabled []string `json:"enabled"`
	Issues  []string `json:"issues"`
}
type version struct {
	Origin     string `json:"origin"`
	Path       string `json:"path"`
	Link       string `json:"link"`
	Group      int    `json:"group"`
	Body       string `json:"body"`
	Difference string `json:"difference"`
}
type detail struct {
	HasOriginals bool   `json:"hasOriginals"`
	GitHubURL    string `json:"githubURL"`
	Installed    string `json:"installed"`
	item
	Versions []version `json:"versions"`
	Token    string    `json:"token"`
	record   state
}

func valid(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && strings.TrimSpace(name) == name && !strings.HasSuffix(name, ".") &&
		!strings.ContainsAny(name, "/\\:\x00\r\n\t<>\"|?*") && filepath.IsLocal(name)
}
func exists(path string) bool   { _, err := os.Lstat(path); return !errors.Is(err, fs.ErrNotExist) }
func ordinary(path string) bool { f, err := os.Lstat(path); return err == nil && f.Mode().IsRegular() }
func destination(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return filepath.Clean(target)
}
func (l library) inspect(name string) (detail, error) {
	d := detail{item: item{Name: name, Sources: []string{}, Enabled: []string{}, Issues: []string{}}, Versions: []version{}}
	file := l.record(name)
	if raw, err := os.ReadFile(file); err == nil {
		if err = json.Unmarshal(raw, &d.record); err != nil {
			return d, fmt.Errorf("记录损坏 %s: %w", file, err)
		}
		d.Managed = true
		d.GitHubURL = d.record.GitHubURL
		d.Installed = d.record.Installed
		d.HasOriginals = len(d.record.Originals) > 0
		d.Enabled = append(d.Enabled, d.record.Enabled...)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return d, err
	}
	central := l.entry(shared, name)
	for _, place := range locations {
		path := l.entry(place, name)
		present := exists(path)
		wanted := slices.Contains(d.Enabled, place)
		if !present {
			if d.Managed && (wanted || place == shared) {
				d.Issues = append(d.Issues, place+" 入口缺失")
			}
			continue
		}
		if place != shared {
			d.Sources = append(d.Sources, place)
			if !d.Managed && place != public {
				d.Enabled = append(d.Enabled, place)
			}
			if d.Managed && wanted && destination(path) == central {
				continue
			}
			if d.Managed {
				d.Issues = append(d.Issues, place+" 出现外部副本或链接变更")
			}
		} else if d.Managed && destination(path) != "" {
			return d, fmt.Errorf("共享库原件被替换为链接：%s", path)
		}
		if !ordinary(filepath.Join(path, "SKILL.md")) {
			d.Issues = append(d.Issues, place+" 链接失效或缺少 SKILL.md")
		}
	}
	return d, nil
}
func (l library) scan() ([]item, error) {
	names := map[string]bool{}
	for _, place := range append(slices.Clone(locations), "记录") {
		dir := l.entry(place, "")
		if place == "记录" {
			dir = l.data("skill-state")
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			if place == "记录" {
				if strings.HasSuffix(name, ".json") {
					names[strings.TrimSuffix(name, ".json")] = true
				}
				continue
			}
			if !valid(name) {
				continue
			}
			path := filepath.Join(dir, name)
			if ordinary(filepath.Join(path, "SKILL.md")) || entry.Type()&os.ModeSymlink != 0 || place == shared && entry.IsDir() {
				names[name] = true
			}
		}
	}
	out := []item{}
	for name := range names {
		if !valid(name) {
			continue
		}
		d, err := l.inspect(name)
		if err != nil {
			return nil, err
		}
		out = append(out, d.item)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// Stream file contents. Never follow links inside a package when comparing versions.
type manifest map[string]string

func fingerprint(root string) (manifest, error) {
	return packageFiles(root, false)
}

func packageFiles(root string, git bool) (manifest, error) {
	files := manifest{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			if !git {
				files[relative] = "dir"
			}
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			files[relative] = "link " + target
		case info.Mode().IsRegular():
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			digest := sha256.New()
			mode := info.Mode().Perm() & 0111
			if git {
				// 与 GitHub Trees API 返回的 Git blob ID 和可执行标记对齐。
				digest = sha1.New()
				fmt.Fprintf(digest, "blob %d\x00", info.Size())
				if mode != 0 && runtime.GOOS != "windows" {
					mode = 0111
				}
			}
			if _, err = io.Copy(digest, f); err != nil {
				return err
			}
			files[relative] = fmt.Sprintf("%o:%x", mode, digest.Sum(nil))
		default:
			return fmt.Errorf("无法导入特殊文件：%s", path)
		}
		return nil
	})
	return files, err
}
func digest(value any) string {
	raw, _ := json.Marshal(value)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func compare(first, other manifest) string {
	diff := []string{}
	for path, hash := range first {
		if other[path] == "" {
			diff = append(diff, "− "+path)
		} else if other[path] != hash {
			diff = append(diff, "修改 "+path)
		}
	}
	for path := range other {
		if first[path] == "" {
			diff = append(diff, "+ "+path)
		}
	}
	sort.Strings(diff)
	return strings.Join(diff, "\n")
}
func readBody(path string) (string, error) {
	file := filepath.Join(path, "SKILL.md")
	if !ordinary(file) {
		return "", fmt.Errorf("需要普通 SKILL.md 文件：%s", file)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("请使用 UTF-8：%s", file)
	}
	return string(raw), nil
}
func (l library) describe(name string) (detail, error) {
	d, err := l.inspect(name)
	if err != nil {
		return d, err
	}
	hashes := map[string]int{}
	cache := map[string]manifest{}
	var first manifest
	for _, place := range locations {
		path := l.entry(place, name)
		if !exists(path) {
			continue
		}
		target, _ := os.Readlink(path)
		if place != shared && d.Managed && destination(path) == l.entry(shared, name) {
			continue
		}
		v := version{Origin: place, Path: path, Link: target}
		body, err := readBody(path)
		if err != nil {
			v.Difference = err.Error()
			d.Versions = append(d.Versions, v)
			continue
		}
		v.Body = body
		if d.Managed && len(d.Issues) == 0 {
			v.Group = 1
		} else {
			root, err := filepath.EvalSymlinks(path)
			if err != nil {
				return d, err
			}
			files, ok := cache[root]
			if !ok {
				files, err = fingerprint(root)
				if err != nil {
					return d, err
				}
				cache[root] = files
			}
			key := digest(files)
			if hashes[key] == 0 {
				hashes[key] = len(hashes) + 1
			}
			v.Group = hashes[key]
			if first == nil {
				first = files
			}
			v.Difference = compare(first, files)
		}
		d.Versions = append(d.Versions, v)
	}
	d.Token = digest([]any{d.item, d.record, d.Versions, hashes})
	return d, nil
}

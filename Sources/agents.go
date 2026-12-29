package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const extra = "append"
const system = "system"
const priority = ".codex/AGENTS.override.md"
const modelKey = "model_instructions_file"

var kinds = []string{extra, system}
var wrappers = map[string]string{"Grok": "grok", "Claude Code": "claude", "Gemini CLI": "gemini"}

func filename(kind string) string {
	if kind == extra {
		return "APPEND_SYSTEM.md"
	}
	return "SYSTEM.md"
}
func endpoint(agent, kind string) string {
	if !slices.Contains(locations[1:8], agent) {
		return ""
	}
	folder := strings.TrimSuffix(folders[agent], "/skills") + "/"
	if agent == "Pi" || agent == "OMP" {
		return folder + filename(kind)
	}
	if kind == system {
		if agent == "Codex" {
			return folder + "config.toml"
		}
		if cmd := wrappers[agent]; cmd != "" {
			file := ".prompt-switch/bin/ps-" + cmd
			if runtime.GOOS == "windows" {
				file += ".cmd"
			}
			return file
		}
		return ""
	}
	return folder + map[string]string{"Claude Code": "CLAUDE.md", "Grok": "rules/global.md", "Codex": "AGENTS.md", "Gemini CLI": "GEMINI.md", "OpenCode": "AGENTS.md"}[agent]
}
func wrapper(cmd string, windows bool) snapshot {
	if windows {
		dispatch := cmd + " --system-prompt-file \"%~dp0..\\active\\SYSTEM.md\" %*"
		if cmd == "gemini" {
			dispatch = "set \"GEMINI_SYSTEM_MD=%~dp0..\\active\\SYSTEM.md\"\r\ngemini %*"
		}
		return content("@echo off\r\nsetlocal DisableDelayedExpansion\r\nif not exist \"%~dp0..\\active\\SYSTEM.md\" goto plain\r\n" + dispatch + "\r\nexit /b %errorlevel%\r\n:plain\r\n" + cmd + " %*\r\n")
	}
	dispatch := "exec " + cmd + " --system-prompt-file \"$file\""
	if cmd == "gemini" {
		dispatch = "GEMINI_SYSTEM_MD=\"$file\" exec gemini"
	}
	s := content("#!/bin/sh\nfile=\"$(dirname \"$0\")/../active/SYSTEM.md\"\nif [ -s \"$file\" ]; then\n    " + dispatch + " \"$@\"\nfi\nexec " + cmd + " \"$@\"\n")
	s.Mode = 0700
	return s
}

type toml struct {
	lines          []string
	index          int
	entry, bom, nl string
	mode           os.FileMode
}

var quotedValue = regexp.MustCompile(`^(?:"(?:[^"\\]|\\.)*"|'[^']*')\s*(?:#.*)?$`)

func parseToml(s snapshot) (toml, error) {
	f := toml{index: -1, nl: "\n", mode: s.Mode}
	if s.absent() {
		return f, nil
	}
	body, err := s.text()
	if err != nil {
		return f, err
	}
	if strings.HasPrefix(body, "\ufeff") {
		f.bom = "\ufeff"
	}
	if strings.Contains(body, "\r\n") {
		f.nl = "\r\n"
	}
	f.lines = strings.Split(strings.TrimPrefix(body, f.bom), f.nl)
	for i, line := range f.lines {
		value := strings.TrimSpace(line)
		if strings.HasPrefix(value, "[") {
			break
		}
		if strings.HasPrefix(value, "#") {
			continue
		}
		if strings.Contains(value, "\"\"\"") || strings.Contains(value, "'''") {
			return f, errors.New("Codex 顶层含多行字符串，请手动检查")
		}
		key, right, ok := strings.Cut(value, "=")
		if strings.Trim(strings.TrimSpace(key), "'\"") != modelKey {
			continue
		}
		if !ok || f.index >= 0 || !quotedValue.MatchString(strings.TrimSpace(right)) {
			return f, errors.New("Codex 顶层 model_instructions_file 异常")
		}
		f.index = i
		f.entry = line
	}
	return f, nil
}
func (f toml) replace(entry string, index int) snapshot {
	lines := slices.Clone(f.lines)
	if f.index >= 0 {
		lines = slices.Delete(lines, f.index, f.index+1)
	}
	if entry != "" {
		limit := len(lines)
		for i, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), "[") {
				limit = i
				break
			}
		}
		lines = slices.Insert(lines, min(max(0, index), limit), entry)
	}
	out := content(f.bom + strings.Join(lines, f.nl))
	out.Mode = f.mode
	return out
}
func (b *batch) backup(r binding) string { return b.data("backups", r.Backup+".json") }
func (b *batch) original(r binding) (snapshot, error) {
	var s snapshot
	raw, err := os.ReadFile(b.backup(r))
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}
func (l library) central(kind string) string { return l.data("active", filename(kind)) }
func (l library) file(id string) string      { return l.data("templates", id+".md") }
func (l library) relative(c config, a, k string) string {
	if r := c.connection(a, k); r != nil {
		return r.Relative
	}
	if a == "Codex" && k == extra && exists(filepath.Join(l.home, priority)) {
		return priority
	}
	return endpoint(a, k)
}
func managed(c config, target string, data snapshot) snapshot {
	if data.absent() {
		return snapshot{}
	}
	if c.Links {
		return snapshot{Link: target}
	}
	return data
}
func verify(c config, k, path, target string, now snapshot) error {
	ok := now.absent()
	if c.Active[k] != "" {
		if c.Links {
			ok = now.Link == target
		} else {
			body, err := now.text()
			ok = err == nil && sum(body) == c.Digests[k]
		}
	}
	if !ok {
		return fmt.Errorf("托管入口已被外部修改：%s", path)
	}
	return nil
}
func (b *batch) bind(c config, r binding, op string, data snapshot) error {
	path := filepath.Join(b.home, r.Relative)
	now, err := read(path)
	if err != nil {
		return err
	}
	var saved snapshot
	if op == "connect" {
		raw, err := json.Marshal(now)
		if err != nil {
			return err
		}
		b.change(b.backup(r), snapshot{}, content(string(raw)))
	} else if op == "disconnect" || op == "check" {
		saved, err = b.original(r)
		if err != nil {
			return err
		}
	}
	k := r.Kind
	central := b.central(k)
	var next snapshot
	vault := ""
	switch {
	case k == system && r.Name == "Codex":
		f, err := parseToml(now)
		if err != nil {
			return err
		}
		key := modelKey + " = " + strconv.Quote(filepath.ToSlash(central))
		expect := ""
		if c.Active[k] != "" {
			expect = key
		}
		if op != "connect" && f.entry != expect {
			return fmt.Errorf("Codex 的 %s 已被外部修改", modelKey)
		}
		if op == "disconnect" {
			old, err := parseToml(saved)
			if err != nil {
				return err
			}
			next = saved
			if !old.replace("", 0).same(f.replace("", 0)) {
				next = f.replace(old.entry, old.index)
			}
		} else if !data.absent() {
			next = f.replace(key, 0)
		} else if !now.absent() {
			next = f.replace("", 0)
		}
	case k == system && wrappers[r.Name] != "":
		script := wrapper(wrappers[r.Name], strings.HasSuffix(path, ".cmd"))
		expected := script
		if op == "connect" {
			expected = snapshot{}
		}
		if !now.same(expected) {
			return fmt.Errorf("启动命令存在冲突：%s", path)
		}
		if op != "disconnect" {
			next = script
		}
	default:
		if op != "connect" {
			if err = verify(c, k, path, central, now); err != nil {
				return err
			}
		}
		if op == "disconnect" {
			next = saved
		} else {
			next = managed(c, central, data)
		}
		if !c.Links && (now.Link != "" || saved.Link != "") {
			vault = b.backup(r) + ".link"
		}
	}
	if op != "check" {
		b.changes = append(b.changes, edit{Path: path, Before: now, After: next, LinkVault: vault})
	}
	return nil
}
func (b *batch) checkCentral(c config, k string) (snapshot, error) {
	path := b.central(k)
	now, err := read(path)
	if err != nil {
		return now, err
	}
	return now, verify(c, k, path, b.file(c.Active[k]), now)
}
func (b *batch) publish(c *config, k, id string, body snapshot) error {
	old, err := b.checkCentral(*c, k)
	if err != nil {
		return err
	}
	if id != "" {
		if c.find(id) == nil || c.find(id).Kind != k {
			return errors.New("找不到模板")
		}
		text, err := body.text()
		if err != nil || strings.TrimSpace(text) == "" {
			return errors.New("启用的模板需要有内容")
		}
	}
	for _, r := range c.Bindings {
		if r.Kind == k {
			if err = b.bind(*c, r, "update", body); err != nil {
				return err
			}
		}
	}
	b.change(b.central(k), old, managed(*c, b.file(id), body))
	if id == "" {
		delete(c.Active, k)
		delete(c.Digests, k)
	} else {
		c.Active[k] = id
		if !c.Links {
			text, _ := body.text()
			c.Digests[k] = sum(text)
		}
	}
	return nil
}

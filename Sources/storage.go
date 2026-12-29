package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"
)

type snapshot struct {
	Data *string     `json:",omitempty"`
	Link string      `json:",omitempty"`
	Mode fs.FileMode `json:",omitempty"`
}

func content(data string) snapshot {
	s := base64.StdEncoding.EncodeToString([]byte(data))
	return snapshot{Data: &s, Mode: 0600}
}
func (s snapshot) absent() bool { return s.Link == "" && s.Data == nil }
func (s snapshot) same(b snapshot) bool {
	if s.Data == nil || b.Data == nil {
		return s.Data == nil && b.Data == nil && s.Link == b.Link
	}
	return *s.Data == *b.Data
}
func (s snapshot) text() (string, error) {
	if s.Data == nil {
		return "", errors.New("需要普通文件")
	}
	raw, err := base64.StdEncoding.DecodeString(*s.Data)
	if err != nil || !utf8.Valid(raw) {
		return "", errors.New("请使用 UTF-8 文本")
	}
	return string(raw), nil
}
func read(path string) (snapshot, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return snapshot{}, nil
	}
	if err != nil {
		return snapshot{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		return snapshot{Link: target}, err
	}
	if !info.Mode().IsRegular() {
		return snapshot{}, fmt.Errorf("需要普通文件或文件链接：%s", path)
	}
	raw, err := os.ReadFile(path)
	s := content(string(raw))
	s.Mode = info.Mode().Perm()
	return s, err
}
func (s snapshot) write(path string) error {
	if s.Link != "" {
		return os.Symlink(s.Link, path)
	}
	b, err := base64.StdEncoding.DecodeString(*s.Data)
	if err != nil {
		return err
	}
	mode := s.Mode
	if mode == 0 {
		mode = 0600
	}
	return os.WriteFile(path, b, mode.Perm())
}

// Swift Codable encoded enum cases as {"file":{"_0":base64,"_1":mode}}.
func (s *snapshot) UnmarshalJSON(raw []byte) error {
	type plain snapshot
	var old struct {
		File *struct {
			Data string      `json:"_0"`
			Mode fs.FileMode `json:"_1"`
		}
		Link    json.RawMessage
		Missing json.RawMessage
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return err
	}
	if old.File != nil {
		*s = snapshot{Data: &old.File.Data, Mode: old.File.Mode}
		return nil
	}
	if len(old.Link) > 0 && old.Link[0] == '{' {
		var link struct {
			Target string `json:"_0"`
		}
		if err := json.Unmarshal(old.Link, &link); err != nil {
			return err
		}
		s.Link = link.Target
		return nil
	}
	return json.Unmarshal(raw, (*plain)(s))
}
func sum(body string) string {
	v := sha256.Sum256([]byte(body))
	return base64.StdEncoding.EncodeToString(v[:])
}

type template struct{ Id, Kind, Name, Icon string }
type binding struct {
	Name, Kind, Relative, Backup string
	Agent                        string `json:",omitempty"`
	Path                         string `json:",omitempty"`
}
type choices map[string]string

func (c *choices) UnmarshalJSON(raw []byte) error {
	// Swift dictionaries with enum keys are alternating key/value arrays.
	if bytes.HasPrefix(raw, []byte("[")) {
		var pairs []string
		if err := json.Unmarshal(raw, &pairs); err != nil {
			return err
		}
		if len(pairs)%2 != 0 {
			return errors.New("分类索引不完整")
		}
		*c = choices{}
		for i := 0; i < len(pairs); i += 2 {
			(*c)[pairs[i]] = pairs[i+1]
		}
		return nil
	}
	return json.Unmarshal(raw, (*map[string]string)(c))
}

type config struct {
	Templates        []template
	Bindings         []binding
	Defaults, Active choices
	Digests          map[string]string
	Links            bool
}

func (c *config) find(id string) *template {
	for i, t := range c.Templates {
		if t.Id == id {
			return &c.Templates[i]
		}
	}
	return nil
}
func (c *config) connection(agent, kind string) *binding {
	for i, b := range c.Bindings {
		if b.Name == agent && b.Kind == kind {
			return &c.Bindings[i]
		}
	}
	return nil
}
func (c *config) validate() error {
	bad := errors.New("请检查 config.json 中的模板和接入记录")
	ids := map[string]bool{}
	for _, t := range c.Templates {
		if !valid(t.Id) || ids[t.Id] || !slices.Contains(kinds, t.Kind) || strings.TrimSpace(t.Name) == "" {
			return bad
		}
		ids[t.Id] = true
	}
	for _, k := range kinds {
		if t := c.find(c.Defaults[k]); t == nil || t.Kind != k {
			return bad
		}
		if id, ok := c.Active[k]; ok {
			if t := c.find(id); t == nil || t.Kind != k || (!c.Links && c.Digests[k] == "") {
				return bad
			}
		}
	}
	for i, b := range c.Bindings {
		if b.Agent != "" {
			b.Name, b.Relative = b.Agent, b.Path
			b.Agent, b.Path = "", ""
			c.Bindings[i] = b
		}
		if !valid(b.Backup) || !slices.Contains(kinds, b.Kind) || b.Relative == "" || c.connection(b.Name, b.Kind) != &c.Bindings[i] {
			return bad
		}
		expected := endpoint(b.Name, b.Kind)
		if b.Kind == system && wrappers[b.Name] != "" && strings.HasSuffix(b.Relative, ".cmd") {
			expected = strings.TrimSuffix(expected, ".cmd") + ".cmd"
		}
		if b.Relative != expected && !(b.Name == "Codex" && b.Kind == extra && b.Relative == priority) {
			return bad
		}
	}
	return nil
}
func (l library) load() (config, []byte, error) {
	c := config{Links: true, Defaults: choices{}, Active: choices{}, Digests: map[string]string{}, Bindings: []binding{}}
	raw, err := os.ReadFile(l.data("config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil, nil
	}
	if err != nil {
		return c, nil, err
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		return c, nil, err
	}
	if c.Active == nil || c.Digests == nil {
		return c, nil, errors.New("缺少提示词状态")
	}
	return c, raw, c.validate()
}

type edit struct {
	Path          string
	Before, After snapshot
	LinkVault     string
	URL           string
}
type batch struct {
	*transaction
	changes []edit
}

func (b *batch) change(path string, from, to snapshot) {
	b.changes = append(b.changes, edit{Path: path, Before: from, After: to})
}
func (b *batch) install() error {
	for i, e := range b.changes {
		now, err := read(e.Path)
		if err != nil {
			return err
		}
		if !now.same(e.Before) {
			return fmt.Errorf("文件已被外部修改：%s", e.Path)
		}
		if e.Before.same(e.After) {
			continue
		}
		if !e.Before.absent() {
			old := b.stage(fmt.Sprintf("old-%d", i))
			if e.LinkVault != "" && e.Before.Link != "" {
				old = e.LinkVault
			}
			b.move(e.Path, old)
		}
		if !e.After.absent() {
			path := b.stage(fmt.Sprintf("new-%d", i))
			if e.LinkVault != "" && e.After.Link != "" {
				path = e.LinkVault
				if s, err := read(path); err != nil || !s.same(e.After) {
					return fmt.Errorf("链接备份异常：%s", path)
				}
			} else if err = e.After.write(path); err != nil {
				return err
			}
			b.move(path, e.Path)
		}
	}
	return b.commit()
}
func (l library) recoverLegacy(t *transaction) error {
	path := l.data("pending.json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var list []edit
	if err = json.Unmarshal(raw, &list); err != nil {
		return err
	}
	b := batch{transaction: t}
	for _, e := range slices.Backward(list) {
		if e.LinkVault != "" {
			rel, err := filepath.Rel(l.data("backups"), e.LinkVault)
			if err != nil || !valid(rel) || !strings.HasSuffix(rel, ".link") {
				return errors.New("旧事务链接备份路径异常")
			}
		}
		if e.URL != "" {
			u, err := url.Parse(e.URL)
			if err != nil || u.Scheme != "file" {
				return errors.New("旧事务路径无效")
			}
			e.Path = u.Path
		}
		rel, err := filepath.Rel(l.home, e.Path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return errors.New("旧事务路径超出用户目录")
		}
		now, err := read(e.Path)
		if err != nil {
			return err
		}
		if now.same(e.Before) {
			continue
		}
		if !now.same(e.After) && !(e.LinkVault != "" && now.absent()) {
			return fmt.Errorf("旧事务发现外部变更：%s", e.Path)
		}
		b.changes = append(b.changes, edit{Path: e.Path, Before: now, After: e.Before, LinkVault: e.LinkVault})
	}
	b.change(path, content(string(raw)), snapshot{})
	return b.install()
}
func supportsLinks(root string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	test := filepath.Join(root, "probe-"+newID())
	if os.Symlink("config.json", test) != nil {
		return false
	}
	os.Remove(test)
	return true
}

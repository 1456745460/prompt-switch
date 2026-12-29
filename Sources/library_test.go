package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func put(t *testing.T, path, body string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	must(t, os.WriteFile(path, []byte(body), 0700))
}
func expect(t *testing.T, path, body string) {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	if string(b) != body {
		t.Fatalf("%s 收到 %q", path, b)
	}
}
func prompt(t *testing.T, l library, q action) result {
	t.Helper()
	r, err := l.prompts(q)
	if err != nil {
		t.Fatalf("%+v %v", q, err)
	}
	return r
}
func TestPrompts(t *testing.T) {
	for _, links := range []bool{false, true} {
		l := library{t.TempDir()}
		seed := prompt(t, l, action{Op: "list", Kind: extra})
		if links && !seed.Links {
			continue
		}
		seed.Links = links
		raw, err := json.Marshal(seed.config)
		must(t, err)
		put(t, l.data("config.json"), string(raw))
		pi := filepath.Join(l.home, endpoint("Pi", extra))
		put(t, pi, "personal")
		codex := filepath.Join(l.home, endpoint("Codex", system))
		original := "\ufeff# top\r\nmodel_instructions_file = 'before' # hello\r\n[other]\r\nmodel_instructions_file = 'nested'\r\n"
		put(t, codex, original)
		put(t, filepath.Join(l.home, priority), "priority")
		for _, k := range kinds {
			for _, a := range locations[1:8] {
				if endpoint(a, k) != "" {
					prompt(t, l, action{Op: "connect", Kind: k, Agent: a})
				}
			}
		}
		if exists(pi) {
			t.Fatal("停用时应撤下原件")
		}
		if _, err = l.prompts(action{Op: "activate", Id: seed.Defaults[system], Kind: system}); err == nil {
			t.Fatal("需确认系统覆盖")
		}
		var active result
		for _, k := range kinds {
			active = prompt(t, l, action{Op: "activate", Kind: k, Id: seed.Defaults[k], Approved: true})
		}
		if len(active.Bindings) != 13 || len(active.Active) != 2 {
			t.Fatal(active)
		}
		for _, k := range kinds {
			for _, a := range prompt(t, l, action{Op: "agents", Kind: k}).Agents {
				if a.Issue != "" {
					t.Fatal(a)
				}
			}
		}
		id := seed.Defaults[extra]
		before := prompt(t, l, action{Op: "read", Kind: extra, Id: id}).Body
		prompt(t, l, action{Op: "save", Kind: extra, Id: id, Original: before, Body: "changed"})
		expect(t, pi, "changed")
		if _, err = l.prompts(action{Op: "save", Kind: extra, Id: id, Original: before, Body: "lost"}); err == nil {
			t.Fatal("覆盖了外部修改")
		}
		if !links {
			put(t, l.file(id), "synced")
			prompt(t, l, action{Op: "refresh", Kind: extra})
			expect(t, pi, "synced")
		}
		if runtime.GOOS != "windows" {
			for name, cmd := range wrappers {
				mock := filepath.Join(l.home, cmd)
				put(t, mock, "#!/bin/sh\nif [ -n \"$GEMINI_SYSTEM_MD\" ]; then test -s \"$GEMINI_SYSTEM_MD\" || exit 1; else test -s \"$2\" || exit 1; shift 2; fi\necho \"$1\"\n")
				proc := exec.Command(filepath.Join(l.home, endpoint(name, system)), "one argument")
				proc.Env = append(os.Environ(), "PATH="+l.home+":"+os.Getenv("PATH"), "GEMINI_SYSTEM_MD=")
				out, err := proc.Output()
				must(t, err)
				if string(out) != "one argument\n" {
					t.Fatal(string(out))
				}
			}
		}
		must(t, os.Remove(pi))
		put(t, pi, "foreign")
		if _, err = l.prompts(action{Op: "stop", Kind: extra}); err == nil {
			t.Fatal("应拒绝外部修改")
		}
		expect(t, pi, "foreign")
		must(t, os.Remove(pi))
		if links {
			must(t, os.Symlink(l.central(extra), pi))
		} else {
			put(t, pi, "synced")
		}
		prompt(t, l, action{Op: "stop", Kind: extra})
		for _, r := range active.Bindings {
			prompt(t, l, action{Op: "disconnect", Kind: r.Kind, Agent: r.Name})
		}
		expect(t, pi, "personal")
		expect(t, codex, original)
		expect(t, filepath.Join(l.home, priority), "priority")
		created := prompt(t, l, action{Op: "add", Kind: extra, Name: "test", Body: "hello"})
		newId := created.Selected
		prompt(t, l, action{Op: "default", Kind: extra, Id: newId})
		prompt(t, l, action{Op: "move", Kind: extra, Id: newId, Target: id})
		if _, err = l.prompts(action{Op: "delete", Id: newId, Kind: extra, Revision: created.Revision}); err == nil {
			t.Fatal("应拒绝过期索引")
		}
		prompt(t, l, action{Op: "delete", Id: newId, Kind: extra})
		expect(t, l.data("history", newId, "deleted.md"), "hello")
	}
}
func TestSkillTakeover(t *testing.T) {
	l := library{t.TempDir()}
	name := "demo"
	common := l.entry(public, name)
	claude := l.entry("Claude Code", name)
	pi := l.entry("Pi", name)
	central := l.entry(shared, name)
	for _, dir := range []string{common, claude} {
		put(t, filepath.Join(dir, "SKILL.md"), "same")
		put(t, filepath.Join(dir, "bin", "tool"), "tool")
	}
	put(t, filepath.Join(claude, "bin", "tool"), "other")
	must(t, os.MkdirAll(filepath.Dir(pi), 0700))
	target, err := filepath.Rel(filepath.Dir(pi), common)
	must(t, err)
	if runtime.GOOS == "windows" {
		target = common
	}
	must(t, linkDir(target, pi))
	put(t, filepath.Join(l.entry("Codex", ".system"), "internal", "SKILL.md"), "keep")
	scan, err := l.run(request{Op: "scan"})
	must(t, err)
	if len(scan.Items) != 1 {
		t.Fatal(scan)
	}
	d, err := l.describe(name)
	must(t, err)
	if len(d.Versions) != 3 || d.Versions[0].Group != d.Versions[2].Group || !strings.Contains(d.Versions[1].Difference, "tool") {
		t.Fatal(d)
	}
	q := request{Op: "apply", Source: public, Name: name, Token: d.Token, Enabled: []string{"Pi", "Codex"}}
	put(t, filepath.Join(common, "bin/tool"), "new")
	if _, err = l.run(q); err == nil {
		t.Fatal("应拒绝变化的目录")
	}
	d, err = l.describe(name)
	must(t, err)
	q.Token = d.Token
	r, err := l.run(q)
	must(t, err)
	if exists(common) || exists(claude) || destination(pi) != central || len(r.Detail.Issues) > 0 {
		t.Fatal(r.Detail)
	}
	expect(t, filepath.Join(pi, "bin/tool"), "new")
	body := "changed"
	q.Body = &body
	q.Source = shared
	q.Token = r.Detail.Token
	q.Enabled = []string{"Pi"}
	r, err = l.run(q)
	must(t, err)
	expect(t, filepath.Join(pi, "SKILL.md"), body)
	if exists(l.entry("Codex", name)) {
		t.Fatal("应停用 Codex")
	}
	if _, err = l.run(request{Op: "delete", Name: name, Token: r.Detail.Token}); err == nil {
		t.Fatal("备份需要先还原")
	}
	_, err = l.run(request{Op: "restore", Name: name, Token: r.Detail.Token})
	must(t, err)
	expect(t, filepath.Join(pi, "SKILL.md"), "same")
	expect(t, filepath.Join(claude, "bin/tool"), "other")
	if got, _ := os.Readlink(pi); got != target {
		t.Fatal(got)
	}
}
func TestCreateAndRollback(t *testing.T) {
	l := library{t.TempDir()}
	for _, name := range []string{"../escape", ".system", "a/b", ""} {
		if _, err := l.run(request{Op: "create", Name: name}); err == nil {
			t.Fatal(name)
		}
	}
	r, err := l.run(request{Op: "create", Name: "review"})
	must(t, err)
	if !r.Detail.Managed || !strings.Contains(r.Detail.Versions[0].Body, "name: review") {
		t.Fatal(r)
	}
	_, err = l.run(request{Op: "delete", Name: "review", Token: r.Detail.Token})
	must(t, err)
	if exists(l.entry(shared, "review")) {
		t.Fatal("删除失败")
	}
	src := filepath.Join(l.home, "import", "review")
	put(t, filepath.Join(src, "SKILL.md"), "import")
	r, err = l.run(request{Op: "import", Source: src})
	must(t, err)
	if !slices.Equal(r.Detail.Enabled, []string{}) {
		t.Fatal(r)
	}
	expect(t, filepath.Join(src, "SKILL.md"), "import")
	tx, lock, err := l.begin("skills")
	must(t, err)
	must(t, os.Mkdir(tx.work, 0700))
	tx.move(src, tx.stage("before"))
	tx.move(tx.stage("missing"), src)
	if tx.commit() == nil {
		t.Fatal("应该失败")
	}
	lock.Close()
	_, err = l.run(request{Op: "scan"})
	must(t, err)
	expect(t, filepath.Join(src, "SKILL.md"), "import")
}

func TestLegacyConfig(t *testing.T) {
	l := library{t.TempDir()}
	put(t, l.data("config.json"), `{"templates":[{"id":"one","name":"个人规则","kind":"append"},{"id":"two","name":"系统","kind":"system"}],"active":[],"defaults":["append","one","system","two"],"bindings":[{"kind":"append","agent":"Pi","path":".pi/agent/APPEND_SYSTEM.md","backup":"saved"}]}`)
	put(t, l.data("backups", "saved.json"), `{"file":{"_0":"cGVyc29uYWw=","_1":416}}`)
	prompt(t, l, action{Op: "disconnect", Kind: extra, Agent: "Pi"})
	expect(t, filepath.Join(l.home, endpoint("Pi", extra)), "personal")
	if !exists(l.data("config-before-2.json")) {
		t.Fatal("缺少旧配置快照")
	}
}
func TestSkillRepair(t *testing.T) {
	l := library{t.TempDir()}
	src := l.entry(public, "demo")
	put(t, filepath.Join(src, "SKILL.md"), "first")
	d, err := l.describe("demo")
	must(t, err)
	q := request{Op: "apply", Name: "demo", Source: public, Token: d.Token, Enabled: []string{"Pi"}}
	r, err := l.run(q)
	must(t, err)
	link := l.entry("Pi", "demo")
	must(t, os.Remove(link))
	q.Token = r.Detail.Token
	q.Source = shared
	if _, err = l.run(q); err == nil {
		t.Fatal("连接失效时不能直接覆盖")
	}
	d, err = l.describe("demo")
	must(t, err)
	q.Token = d.Token
	_, err = l.run(q)
	must(t, err)
	expect(t, filepath.Join(link, "SKILL.md"), "first")
	must(t, os.Rename(l.entry(shared, "demo"), l.data("moved")))
	d, err = l.describe("demo")
	must(t, err)
	_, err = l.run(request{Op: "restore", Name: "demo", Token: d.Token})
	must(t, err)
	expect(t, filepath.Join(src, "SKILL.md"), "first")
}

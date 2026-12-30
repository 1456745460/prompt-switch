package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestGitHubSource(t *testing.T) {
	for _, address := range []string{
		"http://github.com/o/r",
		"https://github.com.example/o/r",
		"https://user@github.com/o/r",
		"https://github.com/o/r/issues",
		"https://github.com/o/r/tree/main/%2e%2e",
	} {
		if _, err := parseGitHub(address); err == nil {
			t.Fatal(address)
		}
	}
	docs := []string{"other/SKILL.md", "skills/demo/SKILL.md"}
	for _, suffix := range []string{".git", "/tree/main/skills/demo/", "/blob/main/skills/demo/SKILL.md"} {
		source, err := parseGitHub("https://github.com/o/r" + suffix)
		must(t, err)
		prefix, err := source.prefix("demo", docs)
		must(t, err)
		if prefix != "skills/demo/" || source.repo != "o/r" {
			t.Fatal(source, prefix)
		}
	}
	if _, err := (githubSource{}).prefix("demo", append(docs, "second/demo/SKILL.md")); err == nil {
		t.Fatal("同名目录不能自动选择")
	}
}

type githubTransport func(*http.Request) (*http.Response, error)

func (f githubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitHubUpdate(t *testing.T) {
	l := library{t.TempDir()}
	name := "demo"
	agent := l.entry("Pi", name)
	put(t, filepath.Join(agent, "SKILL.md"), "old")
	put(t, filepath.Join(agent, "obsolete"), "legacy")
	d, err := l.describe(name)
	must(t, err)
	address := "https://github.com/o/r"
	apply := request{Op: "apply", Name: name, Token: d.Token, Source: "Pi", Enabled: []string{"Pi"}, GitHubURL: &address}
	result, err := l.run(apply)
	must(t, err)
	if result.Detail.GitHubURL != address {
		t.Fatal("地址未保存")
	}
	var archive bytes.Buffer
	pack := zip.NewWriter(&archive)
	for file, body := range map[string]string{"other/SKILL.md": "other", "skills/demo/SKILL.md": "new", "skills/demo/bin/run": "tool"} {
		header := &zip.FileHeader{Name: "r-HEAD/" + file}
		header.SetMode(0644)
		if body == "tool" {
			header.SetMode(0755)
		}
		w, err := pack.CreateHeader(header)
		must(t, err)
		_, err = io.WriteString(w, body)
		must(t, err)
	}
	must(t, pack.Close())
	tree := fmt.Sprintf(`{"tree":[
        {"path":"skills/demo/SKILL.md","mode":"100644","type":"blob","sha":"%x"},
        {"path":"skills/demo/bin/run","mode":"100755","type":"blob","sha":"%x"},
        {"path":"other/SKILL.md","mode":"100644","type":"blob","sha":"unrelated"}]}`,
		sha1.Sum([]byte("blob 3\x00new")), sha1.Sum([]byte("blob 4\x00tool")))
	old := githubClient.Transport
	t.Cleanup(func() { githubClient.Transport = old })
	zipData := archive.Bytes()
	githubClient.Transport = githubTransport(func(r *http.Request) (*http.Response, error) {
		var data []byte
		switch r.URL.String() {
		case "https://api.github.com/repos/o/r/git/trees/HEAD?recursive=1":
			data = []byte(tree)
		case "https://codeload.github.com/o/r/zip/HEAD":
			data = zipData
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	check := request{Op: "check", Name: name, Token: result.Detail.Token}
	status, err := l.run(check)
	must(t, err)
	if !status.Update.Available {
		t.Fatal(status.Update)
	}
	update := request{Op: "update", Name: name, Token: check.Token, Revision: status.Update.Revision, Local: status.Update.Local}
	zipData = []byte("invalid")
	if _, err = l.run(update); err == nil {
		t.Fatal("应拒绝损坏的压缩包")
	}
	zipData = archive.Bytes()
	stale := update
	stale.Revision = "other"
	if _, err = l.run(stale); err == nil {
		t.Fatal("应拒绝与检测结果不符的更新包")
	}
	put(t, filepath.Join(agent, "obsolete"), "changed")
	if _, err = l.run(update); err == nil {
		t.Fatal("应拒绝覆盖检查后修改的附属文件")
	}
	expect(t, filepath.Join(agent, "SKILL.md"), "old")
	put(t, filepath.Join(agent, "obsolete"), "legacy")
	updated, err := l.run(update)
	must(t, err)
	if !slices.Equal(updated.Detail.Enabled, apply.Enabled) || exists(filepath.Join(agent, "obsolete")) || exists(filepath.Join(agent, "other")) {
		t.Fatal(updated.Detail)
	}
	expect(t, filepath.Join(agent, "SKILL.md"), "new")
	expect(t, filepath.Join(agent, "bin/run"), "tool")
	info, err := os.Stat(filepath.Join(agent, "bin/run"))
	must(t, err)
	if runtime.GOOS != "windows" && info.Mode()&0100 == 0 {
		t.Fatal("脚本执行权限丢失")
	}
	backups, err := filepath.Glob(l.data("skill-backups", "*", name, "previous", "obsolete"))
	must(t, err)
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	expect(t, backups[0], "legacy")
	check.Token = updated.Detail.Token
	status, err = l.run(check)
	must(t, err)
	if status.Update.Available || status.Update.Local != status.Update.Revision {
		t.Fatal(status.Update)
	}
	address = ""
	apply.Token, apply.Source = check.Token, shared
	cleared, err := l.run(apply)
	must(t, err)
	if cleared.Detail.GitHubURL != "" || cleared.Detail.Installed != "" {
		t.Fatal(cleared.Detail)
	}
	check.Token = cleared.Detail.Token
	if _, err = l.run(check); err == nil {
		t.Fatal("未配置来源的 Skill 应跳过更新检查")
	}
	_, err = l.run(request{Op: "restore", Name: name, Token: cleared.Detail.Token})
	must(t, err)
	expect(t, filepath.Join(agent, "SKILL.md"), "old")
}

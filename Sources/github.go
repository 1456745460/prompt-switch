package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type githubSource struct {
	repo, ref, dir string
}

type updateStatus struct {
	Revision  string `json:"revision"`
	Local     string `json:"local"`
	Available bool   `json:"available"`
}

var githubName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

func parseGitHub(address string) (githubSource, error) {
	bad := errors.New("请填写 GitHub 公开仓库或 Skill 目录地址，例如 https://github.com/owner/repo/tree/main/skills/demo")
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawQuery != "" {
		return githubSource{}, bad
	}
	name := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/")
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00\r\n") {
		return githubSource{}, bad
	}
	parts := strings.Split(name, "/")
	if len(parts) < 2 || !githubName.MatchString(parts[0]) || !githubName.MatchString(parts[1]) {
		return githubSource{}, bad
	}
	repo := strings.TrimSuffix(parts[1], ".git")
	if repo == "" || repo == "." || repo == ".." {
		return githubSource{}, bad
	}
	source := githubSource{repo: parts[0] + "/" + repo, ref: "HEAD"}
	if len(parts) == 2 {
		return source, nil
	}
	if len(parts) < 4 {
		return githubSource{}, bad
	}
	if parts[2] == "blob" && len(parts) >= 5 && parts[len(parts)-1] == "SKILL.md" {
		parts = parts[:len(parts)-1]
	} else if parts[2] != "tree" {
		return githubSource{}, bad
	}
	source.ref = url.PathEscape(parts[3])
	source.dir = strings.Join(parts[4:], "/")
	return source, nil
}

var githubClient = &http.Client{
	Timeout:       40 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func githubGet(address string, limit int64) ([]byte, error) {
	resp, err := githubClient.Get(address)
	if err != nil {
		return nil, fmt.Errorf("无法连接 GitHub：%w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, errors.New("找不到公开仓库或分支，请检查 GitHub 地址")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, errors.New("GitHub 访问受限，请稍后重试")
	default:
		return nil, fmt.Errorf("GitHub 请求失败（HTTP %d）", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("GitHub 仓库过大，无法更新")
	}
	return data, err
}

// 仓库首页优先使用根目录，否则仅匹配唯一的同名 Skill。
func (s githubSource) prefix(name string, docs []string) (string, error) {
	var matches []string
	for _, doc := range docs {
		if doc == path.Join(s.dir, "SKILL.md") {
			return strings.TrimSuffix(doc, "SKILL.md"), nil
		}
		if s.dir == "" && path.Base(path.Dir(doc)) == name {
			matches = append(matches, strings.TrimSuffix(doc, "SKILL.md"))
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return "", errors.New("无法唯一定位 SKILL.md，请填写包含它的 GitHub 目录地址")
}

func (s githubSource) check(root, name, installed string) (*updateStatus, error) {
	data, err := githubGet("https://api.github.com/repos/"+s.repo+"/git/trees/"+s.ref+"?recursive=1", 16<<20)
	if err != nil {
		return nil, err
	}
	var result struct {
		Truncated bool
		Tree      []struct{ Path, Mode, Type, SHA string }
	}
	if err = json.Unmarshal(data, &result); err != nil || result.Truncated {
		return nil, errors.New("GitHub 返回的目录信息不完整，请稍后重试")
	}
	var docs []string
	for _, f := range result.Tree {
		if path.Base(f.Path) == "SKILL.md" {
			docs = append(docs, f.Path)
		}
	}
	prefix, err := s.prefix(name, docs)
	if err != nil {
		return nil, err
	}
	files := manifest{}
	for _, f := range result.Tree {
		rel, ok := strings.CutPrefix(f.Path, prefix)
		if !ok || f.Type == "tree" {
			continue
		}
		if f.Mode != "100644" && f.Mode != "100755" {
			return nil, fmt.Errorf("暂不支持含链接或子模块的 Skill：%s", rel)
		}
		mode := "0:"
		if f.Mode == "100755" && runtime.GOOS != "windows" {
			mode = "111:"
		}
		files[filepath.FromSlash(rel)] = mode + f.SHA
	}
	local, err := packageFiles(root, true)
	if err != nil {
		return nil, err
	}
	revision := digest(files)
	current := digest(local)
	return &updateStatus{Revision: revision, Local: current, Available: revision != installed && revision != current}, nil
}

func (s githubSource) download() (*zip.Reader, error) {
	data, err := githubGet("https://codeload.github.com/"+s.repo+"/zip/"+s.ref, 64<<20)
	if err != nil {
		return nil, err
	}
	return zip.NewReader(bytes.NewReader(data), int64(len(data)))
}

func (s githubSource) extract(z *zip.Reader, name, root string) error {
	var docs []string
	for _, file := range z.File {
		_, relative, _ := strings.Cut(file.Name, "/")
		if path.Base(relative) == "SKILL.md" {
			docs = append(docs, relative)
		}
	}
	prefix, err := s.prefix(name, docs)
	if err != nil {
		return err
	}
	remaining := int64(128 << 20)
	for _, file := range z.File {
		_, relative, _ := strings.Cut(file.Name, "/")
		rel, ok := strings.CutPrefix(relative, prefix)
		if !ok || file.FileInfo().IsDir() {
			continue
		}
		local, err := filepath.Localize(rel)
		if err != nil || strings.Contains(rel, "\\") || !file.Mode().IsRegular() {
			return fmt.Errorf("更新包包含无效路径或链接：%s", rel)
		}
		if file.UncompressedSize64 > uint64(remaining) {
			return errors.New("Skill 解压后超过 128 MiB")
		}
		remaining -= int64(file.UncompressedSize64)
		if err := extractFile(file, filepath.Join(root, local)); err != nil {
			return err
		}
	}
	body, err := readBody(root)
	if err != nil {
		return err
	}
	if strings.TrimSpace(body) == "" {
		return errors.New("更新包中的 SKILL.md 为空")
	}
	return nil
}

func extractFile(file *zip.File, target string) error {
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600|file.Mode().Perm()&0100)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}

func (t *transaction) stageUpdate(d detail, q request, archive *zip.Reader) error {
	source, err := parseGitHub(d.GitHubURL)
	if err != nil {
		return err
	}
	dir := t.stage("package")
	if err = source.extract(archive, q.Name, dir); err != nil {
		return err
	}
	downloaded, err := packageFiles(dir, true)
	if err != nil {
		return err
	}
	if digest(downloaded) != q.Revision || q.Revision == d.Installed {
		return errors.New("更新包与检测结果不一致，请重新检查更新")
	}
	local, err := packageFiles(t.entry(shared, q.Name), true)
	if err != nil {
		return err
	}
	if digest(local) != q.Local {
		return errors.New("本地文件已变化，请重新检查更新")
	}
	return nil
}

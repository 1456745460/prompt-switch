package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type move struct{ From, To string }
type transaction struct {
	library
	work  string
	moves []move
}

func (t *transaction) stage(name string) string { return filepath.Join(t.work, name) }
func (t *transaction) move(from, to string)     { t.moves = append(t.moves, move{from, to}) }
func (t *transaction) journal(n int) string     { return t.stage(fmt.Sprintf("%04d.json", n)) }

// Each marker precedes exactly one rename. Removing markers in reverse order
// makes even an interrupted rollback restartable when a path is reused.
func (t *transaction) recover() error {
	if destination(t.work) != "" {
		return fmt.Errorf("事务目录不能是链接：%s", t.work)
	}
	// A committed directory is never a rollback candidate, even if removal
	// stops between deleting two of the journal entries.
	if exists(t.work + ".committed") {
		if err := os.RemoveAll(t.work + ".committed"); err != nil {
			return err
		}
	}
	if !exists(t.work) {
		return nil
	}
	entries, err := os.ReadDir(t.work)
	if err != nil {
		return err
	}
	var pending []string
	for _, entry := range entries {
		if ok, _ := filepath.Match("[0-9][0-9][0-9][0-9].json", entry.Name()); ok {
			pending = append(pending, t.stage(entry.Name()))
		}
	}
	for i := len(pending) - 1; i >= 0; i-- {
		path := pending[i]
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var step move
		if err = json.Unmarshal(raw, &step); err != nil {
			return err
		}
		for _, p := range []string{step.From, step.To} {
			relative, err := filepath.Rel(t.home, p)
			if err != nil || !filepath.IsLocal(relative) || relative == "." {
				return fmt.Errorf("异常的事务路径：%s", p)
			}
		}
		if !exists(step.From) {
			if err = os.Rename(step.To, step.From); err != nil {
				return err
			}
		} else if exists(step.To) {
			return fmt.Errorf("恢复时发现外部变更，请检查 %s 和 %s", step.From, step.To)
		}
		if err = os.Remove(path); err != nil {
			return err
		}
	}
	return os.RemoveAll(t.work)
}
func (t *transaction) commit() error {
	for i, step := range t.moves {
		if !exists(step.From) {
			return fmt.Errorf("原件已移动：%s", step.From)
		}
		if exists(step.To) {
			return fmt.Errorf("目标已存在，请重新扫描：%s", step.To)
		}
		if err := os.MkdirAll(filepath.Dir(step.To), 0700); err != nil {
			return err
		}
		raw, err := json.Marshal(step)
		if err != nil {
			return err
		}
		tmp := t.stage("next")
		if err = os.WriteFile(tmp, raw, 0600); err != nil {
			return err
		}
		if err = os.Rename(tmp, t.journal(i)); err != nil {
			return err
		}
		if err = os.Rename(step.From, step.To); err != nil {
			return err
		}
	}
	return os.Rename(t.work, t.work+".committed")
}
func (l library) begin(dir string) (t *transaction, lock *os.File, err error) {
	if !filepath.IsAbs(l.home) {
		return nil, nil, errors.New("用户目录无效")
	}
	if err = os.MkdirAll(l.data(), 0700); err != nil {
		return nil, nil, err
	}
	lock, err = acquire(l.data(dir + ".lock"))
	if err != nil {
		return nil, nil, fmt.Errorf("数据目录忙，请稍后重试：%w", err)
	}
	t = &transaction{library: l, work: l.data(".work-" + dir)}
	if exists(t.work) || exists(t.work+".committed") {
		if err = t.recover(); err != nil {
			lock.Close()
			return nil, nil, err
		}
	}
	return t, lock, nil
}
func (l library) run(q request) (out response, err error) {
	// 网络请求在事务外完成，提交时再次核对本机版本。
	var archive *zip.Reader
	if q.Op == "check" || q.Op == "update" {
		current, err := l.run(request{Op: "detail", Name: q.Name})
		if err != nil {
			return out, err
		}
		d := current.Detail
		if !d.Managed || len(d.Issues) != 0 || d.GitHubURL == "" || d.Token != q.Token {
			return out, errors.New("请重新扫描并确认 Skill 已托管、入口正常且已配置 GitHub 地址")
		}
		source, err := parseGitHub(d.GitHubURL)
		if err != nil {
			return out, err
		}
		if q.Op == "check" {
			out.Update, err = source.check(l.entry(shared, q.Name), q.Name, d.Installed)
			return out, err
		}
		archive, err = source.download()
		if err != nil {
			return out, err
		}
	}
	t, lock, err := l.begin("skills")
	if err != nil {
		return out, err
	}
	defer lock.Close()
	if q.Op == "scan" {
		out.Items, err = l.scan()
		return out, err
	}
	if q.Op == "import" {
		q.Name = filepath.Base(q.Source)
	}
	if !valid(q.Name) {
		return out, errors.New("请输入有效的 Skill 目录名")
	}
	if q.Op != "detail" {
		if err = os.Mkdir(t.work, 0700); err != nil {
			return out, err
		}
		defer func() { err = errors.Join(err, t.recover()) }()
		if err = t.prepare(q, archive); err != nil {
			return out, err
		}
		if err = t.commit(); err != nil {
			return out, err
		}
		out.Items, err = l.scan()
		if err != nil {
			return out, err
		}
		if q.Op == "delete" || q.Op == "restore" {
			return out, nil
		}
	}
	d, err := l.describe(q.Name)
	out.Detail = &d
	return out, err
}

// Do not repoint a child through an alias of another Agent's entire skill root.
func (l library) checkRoot(place string) error {
	path := l.entry(place, "")
	for dir := path; dir != l.home; dir = filepath.Dir(dir) {
		if destination(dir) != "" || filepath.Dir(dir) == dir {
			return fmt.Errorf("请先检查目录级软链接：%s", dir)
		}
	}
	return nil
}
func validBackup(path string) bool { return valid(path) && strings.HasPrefix(path, "backup-") }

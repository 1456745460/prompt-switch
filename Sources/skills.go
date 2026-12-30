package main

import (
	"archive/zip"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type request struct {
	Op, Name, Source, Token string
	Enabled                 []string
	Body                    *string
	GitHubURL               *string
	Revision, Local         string
}
type response struct {
	Items  []item        `json:"items,omitempty"`
	Detail *detail       `json:"detail,omitempty"`
	Update *updateStatus `json:"update,omitempty"`
}

func (t *transaction) copyPackage(source string) error {
	root, err := filepath.EvalSymlinks(source)
	if err != nil {
		return err
	}
	if _, err = readBody(root); err != nil {
		return err
	}
	if rel, err := filepath.Rel(root, t.work); err == nil && filepath.IsLocal(rel) {
		return errors.New("无法将包含共享库的父目录导入自身")
	}
	dir := t.stage("package")
	if err = os.CopyFS(dir, os.DirFS(root)); err != nil {
		return err
	}
	before, err := fingerprint(root)
	if err != nil {
		return err
	}
	after, err := fingerprint(dir)
	if err != nil {
		return err
	}
	if digest(before) != digest(after) {
		return errors.New("复制期间目录发生变化，请重试")
	}
	return nil
}
func (t *transaction) prepare(q request, archiveFile *zip.Reader) error {
	for i, place := range q.Enabled {
		if folders[place] == "" || place == public || place == shared || slices.Contains(q.Enabled[:i], place) {
			return errors.New("无效的 Agent 选择")
		}
	}
	if err := t.checkRoot(shared); err != nil {
		return err
	}
	d, err := t.describe(q.Name)
	if err != nil {
		return err
	}
	central := t.entry(shared, q.Name)
	record := t.record(q.Name)
	next := d.record
	if next.Originals == nil {
		next.Originals = map[string]string{}
	}
	backupID := "backup-" + rand.Text()
	backup := t.data("skill-backups", backupID, q.Name)
	archive := func(from, name string) { t.move(from, filepath.Join(backup, name)) }
	ending := q.Op == "restore" || q.Op == "delete"
	if q.Op != "create" && q.Op != "import" && q.Token != d.Token {
		return errors.New("Skill 已在外部改变，请重新扫描后再操作")
	}
	if q.GitHubURL != nil && (q.Op == "apply" || q.Op == "create" || q.Op == "import") {
		address := strings.TrimSpace(*q.GitHubURL)
		if address != next.GitHubURL {
			if address != "" {
				if _, err := parseGitHub(address); err != nil {
					return err
				}
			}
			next.GitHubURL, next.Installed = address, ""
		}
	}
	switch q.Op {
	case "create", "import":
		if d.Managed || exists(central) || len(d.Sources) > 0 {
			return errors.New("同名 Skill 已存在，请在列表中选择并接管")
		}
		if q.Op == "create" {
			if err = os.Mkdir(t.stage("package"), 0700); err != nil {
				return err
			}
			text := "---\nname: " + q.Name + "\ndescription: 请填写用途及触发条件\n---\n\n# " + q.Name + "\n"
			if err = os.WriteFile(t.stage("package/SKILL.md"), []byte(text), 0600); err != nil {
				return err
			}
		} else if err = t.copyPackage(q.Source); err != nil {
			return err
		}
		t.move(t.stage("package"), central)
	case "apply":
		var chosen *version
		for i, v := range d.Versions {
			if v.Origin == q.Source && v.Group > 0 {
				chosen = &d.Versions[i]
			}
		}
		if chosen == nil {
			return errors.New("请选择可读取的 Skill 来源")
		}
		if chosen.Origin != shared {
			next.Installed = ""
			if err = t.copyPackage(chosen.Path); err != nil {
				return err
			}
			if exists(central) {
				archive(central, "previous")
			}
			t.move(t.stage("package"), central)
		} else if chosen.Link != "" {
			return errors.New("共享库内需要普通目录")
		}
		if q.Body != nil && *q.Body != chosen.Body {
			if chosen.Origin != shared {
				return errors.New("接管后即可编辑共享版本")
			}
			if strings.TrimSpace(*q.Body) == "" {
				return errors.New("SKILL.md 不能为空")
			}
			if err = os.WriteFile(t.stage("draft"), []byte(*q.Body), 0600); err != nil {
				return err
			}
			doc := filepath.Join(central, "SKILL.md")
			archive(doc, "SKILL.md")
			t.move(t.stage("draft"), doc)
		}
	case "update":
		if err := t.stageUpdate(d, q, archiveFile); err != nil {
			return err
		}
		archive(central, "previous")
		t.move(t.stage("package"), central)
		next.Installed = q.Revision
		q.Enabled = d.Enabled
	case "restore", "delete":
		if !d.Managed {
			return errors.New("请先接管 Skill")
		}
		if q.Op == "delete" && len(next.Originals) > 0 {
			return errors.New("该 Skill 有接管前的原件，请使用恢复并解除")
		}
		// A lost central copy must not prevent restoring the original directories.
		missingCentral := !exists(central)
		if len(d.Issues) > 0 && !(missingCentral && len(d.Issues) == 1) {
			return errors.New("入口异常，请先检查并修复连接")
		}
		if !missingCentral {
			archive(central, "previous")
		}
		q.Enabled = nil
	default:
		return errors.New("未知操作")
	}
	for _, place := range locations[1:] {
		path := t.entry(place, q.Name)
		wasManaged := d.Managed && destination(path) == central && slices.Contains(d.Enabled, place)
		enable := slices.Contains(q.Enabled, place)
		if !exists(path) && !enable && !(ending && next.Originals[place] != "") {
			continue
		}
		if err = t.checkRoot(place); err != nil {
			return err
		}
		if wasManaged && enable {
			continue
		}
		if wasManaged {
			t.move(path, t.stage("off-"+place))
		} else if exists(path) {
			if !ordinary(filepath.Join(path, "SKILL.md")) && destination(path) == "" {
				return fmt.Errorf("发现非 Skill 文件或目录：%s", path)
			}
			archive(path, place)
			if next.Originals[place] == "" {
				next.Originals[place] = backupID
			}
		}
		if enable {
			link := t.stage("on-" + place)
			if err = linkDir(central, link); err != nil {
				return fmt.Errorf("无法建立 %s 的目录链接：%w", place, err)
			}
			t.move(link, path)
		} else if id := next.Originals[place]; ending && id != "" {
			if !validBackup(id) {
				return errors.New("备份路径无效")
			}
			old := t.data("skill-backups", id, q.Name, place)
			if !exists(old) {
				return fmt.Errorf("找不到备份：%s", old)
			}
			t.move(old, path)
		}
	}
	if d.Managed {
		t.move(record, t.stage("previous.json"))
	}
	if !ending {
		next.Enabled = q.Enabled
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err = os.WriteFile(t.stage("record"), raw, 0600); err != nil {
			return err
		}
		t.move(t.stage("record"), record)
	}
	return nil
}

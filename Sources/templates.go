package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func newID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func (b *batch) populate(c *config) {
	c.Links = supportsLinks(b.data())
	add := func(kind, name, icon, body string) {
		t := template{newID(), kind, name, icon}
		c.Templates = append(c.Templates, t)
		if c.Defaults[kind] == "" {
			c.Defaults[kind] = t.Id
		}
		b.change(b.file(t.Id), snapshot{}, content(body))
	}
	add(system, "日常开发", "terminal", "# 角色\n\n你是一名经验丰富的软件工程师，擅长编写清晰、可靠、易维护的代码。\n\n# 工作方式\n\n- 先阅读相关代码，理解需求和项目约定。\n- 优先复用已有实现，将改动控制在任务范围内。\n- 完成后运行相关测试，并说明验证结果。\n\n# 沟通\n\n使用中文交流，保留准确的英文技术术语。")
	add(system, "代码审查", "magnifyingglass", "你是一名代码审查者。按严重程度列出可复现的缺陷，标明文件位置、触发条件和修复建议。区分已验证的问题和推测。")
	add(system, "技术写作", "pencil.line", "你是一名技术编辑。先确定目标读者，再用简洁的语言解释概念。示例应可直接运行，明确标注前置条件。")
	add(extra, "中文交流", "character.bubble", "使用简体中文回答。保留代码、命令、路径和专有名词的原文。")
	add(extra, "精简回答", "text.alignleft", "先给结论，再给必要的理由和操作步骤。避免重复。")
	add(extra, "测试规范", "checkmark.seal", "修复问题时先复现，再修改。完成后报告实际执行的检查、结果和未验证项。")
}

type action struct {
	Op, Kind, Id, Name, Agent, Body, Original, Target, Revision string
	Approved                                                    bool
}
type agentInfo struct {
	Name, Path, Issue, Command  string
	Connected, Detected, Exists bool
}
type result struct {
	config
	Revision, Selected, Body, Platform string
	Agents                             []agentInfo
}

func launchCommand(path string) string {
	if runtime.GOOS == "windows" {
		return "& \"$env:USERPROFILE\\" + filepath.FromSlash(path) + "\""
	}
	return "~/" + path
}
func (b *batch) agents(c config, k string) []agentInfo {
	var out []agentInfo
	for _, name := range locations[1:8] {
		path := b.relative(c, name, k)
		file := filepath.Join(b.home, path)
		r := c.connection(name, k)
		a := agentInfo{Name: name, Path: path, Connected: r != nil, Detected: exists(filepath.Dir(b.entry(name, ""))), Exists: path != "" && exists(file)}
		if k == system && wrappers[name] != "" {
			a.Command = launchCommand(path)
		}
		if r != nil {
			_, err := b.checkCentral(c, k)
			if err == nil {
				err = b.bind(c, *r, "check", snapshot{})
			}
			if err == nil && c.Active[k] != "" {
				_, err = b.templateData(c.Active[k])
			}
			if err != nil {
				a.Issue = err.Error()
			} else if k == extra && name == "Codex" && path != priority && exists(filepath.Join(b.home, priority)) {
				a.Issue = "检测到优先级更高的 " + priority
			}
		}
		out = append(out, a)
	}
	return out
}
func (b *batch) templateData(id string) (snapshot, error) {
	if id == "" {
		return snapshot{}, nil
	}
	s, err := read(b.file(id))
	if err != nil {
		return s, err
	}
	if s.Data == nil {
		return s, errors.New("请检查模板文件：" + b.file(id))
	}
	return s, nil
}
func (b *batch) modify(c *config, q action, out *result) error {
	k := q.Kind
	t := c.find(q.Id)
	name := strings.TrimSpace(q.Name)
	if !slices.Contains(kinds, k) {
		return errors.New("请选择提示词分类")
	}
	if q.Id != "" && (t == nil || t.Kind != k) {
		return errors.New("模板已变更，请重新加载")
	}
	if q.Op == "add" || q.Op == "rename" {
		if name == "" {
			return errors.New("请输入模板名称")
		}
		for _, v := range c.Templates {
			if v.Kind == k && v.Name == name && (q.Op == "add" || v.Id != q.Id) {
				return errors.New("名称已被使用")
			}
		}
	}
	if k == system && !q.Approved && ((q.Op == "activate" && t != nil) || (q.Op == "connect" && c.Active[k] != "")) {
		return errors.New("请先确认系统提示词覆盖范围")
	}
	switch q.Op {
	case "list":
		return nil
	case "refresh":
		if !c.Links {
			for kind, id := range c.Active {
				data, err := b.templateData(id)
				if err != nil {
					return err
				}
				body, err := data.text()
				if err != nil {
					return err
				}
				if c.Digests[kind] != sum(body) {
					if err = b.publish(c, kind, id, data); err != nil {
						return err
					}
				}
			}
		}
	case "add":
		id := newID()
		c.Templates = append(c.Templates, template{id, k, name, "doc"})
		out.Selected = id
		b.change(b.file(id), snapshot{}, content(q.Body))
	case "agents":
		out.Agents = b.agents(*c, k)
	case "connect", "disconnect", "original":
		path := b.relative(*c, q.Agent, k)
		if path == "" {
			return errors.New("该 Agent 不支持此分类")
		}
		r := c.connection(q.Agent, k)
		if q.Op == "original" {
			file := filepath.Join(b.home, path)
			var s snapshot
			var err error
			if r != nil {
				s, err = b.original(*r)
			} else {
				s, err = read(file)
			}
			if err != nil {
				return err
			}
			if s.Link != "" {
				target := s.Link
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(file), target)
				}
				raw, err := os.ReadFile(target)
				if err != nil {
					return err
				}
				s = content(string(raw))
			}
			out.Body, err = s.text()
			return err
		}
		if q.Op == "connect" {
			if r != nil {
				return nil
			}
			record := binding{Name: q.Agent, Kind: k, Relative: path, Backup: newID()}
			central, err := b.checkCentral(*c, k)
			if err != nil {
				return err
			}
			data, err := b.templateData(c.Active[k])
			if err != nil {
				return err
			}
			if !c.Links && !central.same(data) {
				return errors.New("模板有外部更新，请重新载入后同步")
			}
			if err = b.bind(*c, record, q.Op, data); err != nil {
				return err
			}
			c.Bindings = append(c.Bindings, record)
		} else if r != nil {
			if err := b.bind(*c, *r, q.Op, snapshot{}); err != nil {
				return err
			}
			id := r.Backup
			c.Bindings = slices.DeleteFunc(c.Bindings, func(v binding) bool { return v.Backup == id })
		}
	case "activate":
		data, err := b.templateData(q.Id)
		if err != nil {
			return err
		}
		return b.publish(c, k, q.Id, data)
	case "stop":
		for _, kind := range kinds {
			if c.Active[kind] != "" {
				if err := b.publish(c, kind, "", snapshot{}); err != nil {
					return err
				}
			}
		}
	default:
		if t == nil {
			return errors.New("请选择模板")
		}
		file := b.file(t.Id)
		history := b.data("history", t.Id)
		switch q.Op {
		case "read", "save", "delete":
			old, err := read(file)
			if err != nil {
				return err
			}
			if q.Op == "read" {
				out.Body, err = old.text()
				return err
			}
			if q.Op == "delete" {
				if c.Active[k] == q.Id {
					return errors.New("请先停用模板")
				}
				c.Templates = slices.DeleteFunc(c.Templates, func(v template) bool { return v.Id == q.Id })
				i := slices.IndexFunc(c.Templates, func(v template) bool { return v.Kind == k })
				if i < 0 {
					return errors.New("每类至少保留一份模板")
				}
				if c.Defaults[k] == q.Id {
					c.Defaults[k] = c.Templates[i].Id
				}
				b.change(filepath.Join(history, "deleted.md"), snapshot{}, old)
				b.change(file, old, snapshot{})
				return nil
			}
			if !old.same(content(q.Original)) {
				return errors.New("模板已在外部修改，请保留草稿后重新载入")
			}
			if q.Body == q.Original {
				return nil
			}
			next := content(q.Body)
			b.change(filepath.Join(history, newID()+".md"), snapshot{}, old)
			b.change(file, old, next)
			if c.Active[k] == q.Id {
				return b.publish(c, k, q.Id, next)
			}
		case "rename":
			t.Name = name
		case "default":
			c.Defaults[k] = q.Id
		case "move":
			var items []template
			var indices []int
			for i, v := range c.Templates {
				if v.Kind == k {
					indices = append(indices, i)
					items = append(items, v)
				}
			}
			from := slices.Index(items, *t)
			to := slices.IndexFunc(items, func(v template) bool { return v.Id == q.Target })
			if to < 0 {
				return errors.New("排序目标无效")
			}
			items = slices.Delete(items, from, from+1)
			items = slices.Insert(items, to, *t)
			for i, index := range indices {
				c.Templates[index] = items[i]
			}
		default:
			return errors.New("未知的模板操作")
		}
	}
	return nil
}
func (l library) prompts(q action) (out result, err error) {
	t, lock, err := l.begin("library")
	if err != nil {
		return out, err
	}
	defer lock.Close()
	if exists(l.data("pending.json")) {
		if err = os.Mkdir(t.work, 0700); err != nil {
			return out, err
		}
		err = l.recoverLegacy(t)
		if err = errors.Join(err, t.recover()); err != nil {
			return out, err
		}
		t.moves = nil
	}
	c, raw, err := l.load()
	if err != nil {
		return out, err
	}
	b := batch{transaction: t}
	out.Platform = runtime.GOOS
	out.Revision = sum(string(raw))
	if q.Revision != "" && q.Revision != out.Revision {
		return out, errors.New("模板库已更新，请重新载入")
	}
	if raw == nil {
		b.populate(&c)
	}
	before := digest(c)
	if err = b.modify(&c, q, &out); err != nil {
		return out, err
	}
	if raw == nil || before != digest(c) || len(b.changes) > 0 {
		if err = c.validate(); err != nil {
			return out, err
		}
		updated, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			return out, err
		}
		var prior snapshot
		if raw != nil {
			prior = content(string(raw))

		}
		if raw != nil && !exists(l.data("config-before-2.json")) && strings.Contains(string(raw), "\"templates\"") {
			b.change(l.data("config-before-2.json"), snapshot{}, prior)
		}
		b.change(l.data("config.json"), prior, content(string(updated)))
		if err = os.Mkdir(t.work, 0700); err != nil {
			return out, err
		}
		defer func() { err = errors.Join(err, t.recover()) }()
		if err = b.install(); err != nil {
			return out, err
		}
		out.Revision = sum(string(updated))
	}
	out.config = c
	return out, nil
}

package main

import (
	"bufio"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func (d *resident) fromTray(q action) {
	if open := d.send(instruction{Task: &q}); open {
		return
	}
	apply := func() {
		r, err := d.lib.prompts(q)
		if err == nil {
			d.updateMenu(r)
		} else {
			d.app.Dialog.Error().SetMessage(err.Error()).Show()
		}
	}
	if q.Id != "" && q.Kind == system {
		confirm := d.app.Dialog.Question().SetTitle("启用系统覆盖？").SetMessage("「" + q.Name + "」将替换已接入 Agent 的基础提示词，可能改变工具调用和编码行为。")
		confirm.AddButton("取消").SetAsDefault().SetAsCancel()
		confirm.AddButton("确认覆盖").OnClick(func() { q.Approved = true; apply() })
		confirm.Show()
		return
	}
	apply()
}
func (d *resident) updateMenu(r result) {
	m := d.menu
	m.Clear()
	m.Add("打开 Prompt Switch").OnClick(func(*application.Context) { d.open("") })
	for _, kind := range kinds {
		sub := m.AddSubmenu(map[string]string{extra: "追加提示词", system: "覆盖系统提示词"}[kind])
		connected := false
		for _, binding := range r.Bindings {
			if binding.Kind == kind {
				connected = true
				break
			}
		}
		option := func(id, name string) {
			title := name
			if r.Active[kind] == id {
				title = "✓  " + name
			}
			sub.Add(title).OnClick(func(*application.Context) {
				if id == r.Active[kind] {
					return
				}
				if id != "" && !connected {
					d.open("activate:" + kind + ":" + id)
					return
				}
				d.fromTray(action{Op: "activate", Kind: kind, Id: id, Name: name, Revision: r.Revision})
			})
		}
		option("", "停用")
		sub.AddSeparator()
		for _, t := range r.Templates {
			if t.Kind == kind {
				option(t.Id, t.Name)
			}
		}
	}
	m.Add("停用全部提示词").SetEnabled(len(r.Active) > 0).OnClick(func(*application.Context) { d.fromTray(action{Kind: extra, Op: "stop", Revision: r.Revision}) })
	m.AddSeparator()
	m.Add("Skill 管理…").OnClick(func(*application.Context) { d.open("skills") })
	m.Add("管理 Agent…").OnClick(func(*application.Context) { d.open("agents") })
	m.Add("打开数据目录").OnClick(func(*application.Context) {
		if err := d.app.Env.OpenFileManager(d.lib.data(), false); err != nil {
			d.app.Dialog.Error().SetMessage("无法打开数据目录：" + err.Error()).Show()
		}
	})
	m.AddSeparator()
	m.Add("退出").OnClick(func(*application.Context) { d.exit() })
	m.Update()
}

// The same executable hosts the editor on demand. The resident menu never
// creates a WebView, so closing the editor also releases its renderer processes.
type instruction struct {
	Page string
	Task *action
}
type resident struct {
	lib   library
	app   *application.App
	menu  *application.Menu
	mu    sync.Mutex
	input *json.Encoder
}

func (d *resident) send(message instruction) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.input != nil && d.input.Encode(message) == nil
}
func (d *resident) exit() {
	if !d.send(instruction{Page: "quit"}) {
		d.app.Quit()
	}
}
func (d *resident) open(page string) {
	if err := d.start(page); err != nil {
		d.app.Dialog.Error().SetMessage(err.Error()).Show()
	}
}
func (d *resident) start(page string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.input != nil && d.input.Encode(instruction{Page: page}) == nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(exe, "--workspace", page)
	child.Stderr = os.Stderr
	input, err := child.StdinPipe()
	if err != nil {
		return err
	}
	output, err := child.StdoutPipe()
	if err != nil {
		input.Close()
		return err
	}
	if err = child.Start(); err != nil {
		input.Close()
		output.Close()
		return err
	}
	writer := json.NewEncoder(input)
	d.input = writer
	go func() {
		quit := false
		lines := bufio.NewScanner(output)
		for lines.Scan() {
			switch lines.Text() {
			case "refresh":
				d.refresh()
			case "quit":
				quit = true
			}
		}
		err := child.Wait()
		input.Close()
		d.mu.Lock()
		if d.input == writer {
			d.input = nil
		}
		d.mu.Unlock()
		if quit {
			d.app.Quit()
			return
		}
		if err != nil {
			d.app.Dialog.Error().SetMessage("编辑窗口已退出：" + err.Error()).Show()
		}
		d.refresh()
	}()
	return nil
}
func (d *resident) refresh() {
	r, err := d.lib.prompts(action{Op: "list", Kind: extra})
	if err != nil {
		log.Print(err)
		return
	}
	d.updateMenu(r)
}
func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	icon, _ := assets.ReadFile("web/icon.png")
	lib := library{home}
	if len(os.Args) == 3 && os.Args[1] == "--workspace" {
		if err = runWindow(lib, icon, os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return
	}
	d := &resident{lib: lib}
	d.app = application.New(application.Options{Name: "Prompt Switch", Icon: icon,
		Mac:            application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		Windows:        application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: "local.prompt-switch.desktop", OnSecondInstanceLaunch: func(application.SecondInstanceData) { d.open("") }},
	})
	d.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { d.open("") })
	d.menu = d.app.NewMenu()
	tray := d.app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("Prompt Switch")
	if runtime.GOOS == "windows" {
		tray.OnClick(func() { d.open("") }).OnRightClick(tray.OpenMenu)
	}
	d.refresh()
	tray.SetMenu(d.menu)
	d.open("")
	if err = d.app.Run(); err != nil {
		log.Fatal(err)
	}
}

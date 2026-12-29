package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed web/*
var assets embed.FS

type Desktop struct {
	lib        library
	app        *application.App
	closing    atomic.Bool
	listenOnce sync.Once
	dirty      atomic.Bool
	mutex      sync.Mutex
	viewMu     sync.Mutex
	pending    string
}

func (d *Desktop) Prompts(q action) (result, error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	r, err := d.lib.prompts(q)
	if err == nil && q.Op != "list" && q.Op != "read" && q.Op != "agents" && q.Op != "original" && (q.Op != "refresh" || r.Revision != q.Revision) {
		fmt.Println("refresh")
	}
	return r, err
}
func (d *Desktop) Skills(q request) (response, error) {
	if q.Op == "import" {
		path, err := d.app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).ShowHiddenFiles(true).SetTitle("选择包含 SKILL.md 的文件夹").PromptForSingleSelection()
		if err != nil || path == "" {
			return response{}, err
		}
		q.Source = path
	}
	return d.lib.run(q)
}
func (d *Desktop) ImportText() ([]string, error) {
	path, err := d.app.Dialog.OpenFile().ShowHiddenFiles(true).AddFilter("Markdown 和文本", "*.md;*.markdown;*.txt;*.mdown").PromptForSingleSelection()
	if err != nil || path == "" {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text, err := content(string(raw)).text()
	return []string{filepath.Base(path), text}, err
}
func (d *Desktop) Reveal(kind, id, source string) error {
	if id != "" && !valid(id) {
		return errors.New("无效路径")
	}
	path := d.lib.data()
	selectFile := false
	switch kind {
	case "template":
		path = d.lib.file(id)
		selectFile = true
	case "history":
		path = d.lib.data("history", id)
	case "skill":
		if folders[source] == "" {
			return errors.New("找不到来源")
		}
		path = d.lib.entry(source, id)
	case "backups":
		path = d.lib.data("skill-backups")
	}
	if !exists(path) {
		return errors.New("找不到目录或历史版本")
	}
	return d.app.Env.OpenFileManager(path, selectFile)
}
func (d *Desktop) Dirty(value bool) { d.dirty.Store(value) }
func (d *Desktop) Ready() string {
	d.listenOnce.Do(func() { go d.listen() })
	d.viewMu.Lock()
	defer d.viewMu.Unlock()
	return d.pending
}
func (d *Desktop) listen() {
	input := json.NewDecoder(os.Stdin)
	for {
		var message instruction
		if err := input.Decode(&message); err != nil {
			d.app.Quit()
			return
		}
		if message.Task != nil {
			d.app.Event.Emit("tray", *message.Task)
		} else {
			d.open(message.Page)
		}
	}
}
func (d *Desktop) Close(quit bool) {
	d.dirty.Store(false)
	if quit {
		fmt.Println("quit")
		go d.app.Quit()
	} else if w, ok := d.app.Window.GetByName("main"); ok {
		go w.Close()
	}
}
func (d *Desktop) open(page string) {
	d.viewMu.Lock()
	defer d.viewMu.Unlock()
	if w, ok := d.app.Window.GetByName("main"); ok {
		if w.IsMinimised() {
			w.UnMinimise()
		}
		w.Show()
		w.Focus()
		if page != "" {
			d.app.Event.Emit("command", page)
		}
		return
	}
	d.pending = page
	options := application.WebviewWindowOptions{Name: "main", Title: "Prompt Switch", URL: "/", Width: 1040, Height: 730, MinWidth: 880, MinHeight: 600}
	if raw, err := os.ReadFile(d.lib.data("window.txt")); err == nil {
		var x, y, width, height, maximised int
		if n, _ := fmt.Sscanf(string(raw), "%d,%d,%d,%d,%d", &x, &y, &width, &height, &maximised); n >= 4 && width >= 880 && height >= 600 {
			for _, screen := range d.app.Screen.GetAll() {
				rect := screen.WorkArea
				if x >= rect.X && y >= rect.Y && x+width <= rect.X+rect.Width && y+height <= rect.Y+rect.Height {
					options.InitialPosition = application.WindowXY
					options.X = x
					options.Y = y
					options.Width = width
					options.Height = height
					break
				}
			}
			if maximised == 1 {
				options.StartState = application.WindowStateMaximised
			}
		}
	}
	window := d.app.Window.NewWithOptions(options)
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if d.dirty.Load() {
			e.Cancel()
			d.app.Event.Emit("command", "close")
			return
		}
		d.closing.Store(true)
		maximised := 0
		if window.IsMaximised() {
			maximised = 1
		}
		x, y := window.Position()
		w, h := window.Size()
		os.WriteFile(d.lib.data("window.txt"), fmt.Appendf(nil, "%d,%d,%d,%d,%d", x, y, w, h, maximised), 0600)
	})
}
func (d *Desktop) CopyCommand(name string) error {
	if wrappers[name] == "" {
		return errors.New("该 Agent 没有专用启动命令")
	}
	command := launchCommand(endpoint(name, system))
	if !d.app.Clipboard.SetText(command) {
		return errors.New("无法写入剪贴板")
	}
	return nil
}

func runWindow(lib library, icon []byte, page string) error {
	d := &Desktop{lib: lib}
	d.app = application.New(application.Options{Name: "Prompt Switch", Icon: icon, Services: []application.Service{application.NewService(d)},
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Mac:    application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		ShouldQuit: func() bool {
			if d.dirty.Load() {
				d.app.Event.Emit("command", "quit")
				return false
			}
			if !d.closing.Load() && runtime.GOOS == "darwin" {
				fmt.Println("quit")
			}
			return true
		},
	})
	d.open(page)
	return d.app.Run()
}

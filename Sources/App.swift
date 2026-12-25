import SwiftUI
import UniformTypeIdentifiers

@Observable final class Model {
    let library: Library
    var state: LibraryState
    var kind = Kind.append
    var selection: UUID
    var draft = ""
    var original = ""
    var managingKind: Kind?
    private let confirmOverride: (Template, [Agent]) -> Bool
    var preview = true
    var missing = false
    var notice = ""
    private var lastNotice = UUID()
    private var selections: [Kind: UUID] = [:]
    var dirty: Bool { draft != original }
    var item: Template { state.template(selection)! }
    var active: Template? { state.template(state.active[kind]) }
    var connected: Int { state.bindings.filter { $0.kind == kind }.count }
    var motion: Animation? { NSWorkspace.shared.accessibilityDisplayShouldReduceMotion ? nil : .snappy(duration: 0.26) }

    init(_ library: Library, confirmOverride: @escaping (Template, [Agent]) -> Bool = Model.askToOverride) throws {
        self.library = library
        self.confirmOverride = confirmOverride
        let data = library.state
        state = data
        guard let id = data.active[.append] ?? data.defaults[.append], data.template(id)?.kind == .append else {
            throw Problem("模板索引缺少追加模板，请检查 config.json。")
        }
        selection = id
        let body = try? library.text(id)
        missing = body == nil
        original = body ?? ""
        draft = original
    }
    func toast(_ message: String) {
        let token = UUID()
        lastNotice = token
        withAnimation(motion) { notice = message }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.1) { [weak self] in
            guard let self, self.lastNotice == token else { return }
            withAnimation(self.motion) { self.notice = "" }
        }
    }
    @discardableResult func run(_ work: () throws -> Void) -> Bool {
        do {
            try work()
            state = library.state
            return true
        } catch {
            NSApp.activate(ignoringOtherApps: true)
            let alert = NSAlert(error: error)
            alert.runModal()
            return false
        }
    }
    @discardableResult func save() -> Bool {
        guard dirty else { return true }
        return run {
            try library.save(selection, draft, original: original)
            original = draft
            toast(active?.id == selection ? "已保存 · 重新加载 Agent 后生效" : "模板已保存")
        }
    }
    func confirmDraft() -> Bool {
        guard dirty else { return true }
        let alert = NSAlert()
        alert.messageText = "保存对「\(item.name)」的修改？"
        for action in ["保存", "取消", "放弃修改"] { alert.addButton(withTitle: action) }
        switch alert.runModal() {
        case .alertFirstButtonReturn: return save()
        case .alertThirdButtonReturn: draft = original; return true
        default: return false
        }
    }
    func select(_ id: UUID, editing: Bool = false) {
        guard confirmDraft(), let target = library.state.template(id) else { return }
        run {
            let body = try library.text(id)
            withAnimation(motion) {
                selections[target.kind] = id
                selection = id
                kind = target.kind
                missing = false
                original = body
                draft = body
                preview = !editing
            }
        }
    }
    func switchTab(_ tab: Kind) {
        guard tab != kind, let id = selections[tab] ?? state.active[tab] ?? state.defaults[tab] else { return }
        select(id)
    }
    static func confirmRisk(title: String, details: String, action: String) -> Bool {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.alertStyle = .warning
        alert.messageText = title
        alert.informativeText = Kind.system.summary + "如果只想添加个人规则，请使用「追加提示词」。\n\n" + details
        alert.addButton(withTitle: "取消")
        alert.addButton(withTitle: action).hasDestructiveAction = true
        return alert.runModal() == .alertSecondButtonReturn
    }
    private static func askToOverride(_ template: Template, _ agents: [Agent]) -> Bool {
        let scope = agents.isEmpty ? "目前仅在本地启用，接入 Agent 后生效。" : "影响范围：" + agents.map(\.rawValue).joined(separator: "、")
        return confirmRisk(title: "用「\(template.name)」覆盖系统提示词？", details: scope, action: "确认覆盖")
    }
    func activate(_ tab: Kind, _ id: UUID?) {
        guard state.active[tab] != id else { return }
        let agents = state.bindings.filter { $0.kind == tab }.map(\.agent)
        if id != nil && agents.isEmpty {
            let alert = NSAlert()
            alert.messageText = "还没有 Agent 接入\(tab.title)"
            alert.informativeText = "可以先接入 Agent，也可以仅切换本地模板，稍后再连接。"
            for action in ["管理 Agent", "仅切换本地", "取消"] { alert.addButton(withTitle: action) }
            switch alert.runModal() {
            case .alertFirstButtonReturn: managingKind = tab; return
            case .alertSecondButtonReturn: break
            default: return
            }
        }
        if tab == .system, let id {
            guard let template = state.template(id), confirmOverride(template, agents) else { return }
        }
        if id == selection && !save() { return }
        run {
            try library.activate(tab, id)
            if agents.isEmpty {
                toast(id == nil ? "已停用本地模板" : "已切换本地模板 · 接入 Agent 后生效")
            } else {
                toast(id == nil ? "已停用 · 新会话生效" : "已切换 · 新会话或重新加载后生效")
            }
        }
    }
    func stopAll() {
        run {
            try library.stopAll()
            toast("两类提示词均已停用 · 新会话生效")
        }
    }
    func named(_ title: String, suggested: String) -> String? {
        let alert = NSAlert()
        alert.messageText = title
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 290, height: 25))
        field.stringValue = suggested
        field.placeholderString = "模板名称"
        alert.accessoryView = field
        alert.addButton(withTitle: "确定")
        alert.addButton(withTitle: "取消")
        alert.window.initialFirstResponder = field
        return alert.runModal() == .alertFirstButtonReturn ? field.stringValue : nil
    }
    func add(_ content: String = "", suggested: String = "", tab: Kind? = nil) {
        guard confirmDraft(), let name = named("新建\((tab ?? kind).title)模板", suggested: suggested) else { return }
        run {
            let id = try library.add(tab ?? kind, name, content)
            state = library.state
            select(id, editing: content.isEmpty)
        }
    }
    func importFile() {
        let panel = NSOpenPanel()
        panel.showsHiddenFiles = true
        panel.allowedContentTypes = [.plainText, UTType(filenameExtension: "md") ?? .text]
        guard panel.runModal() == .OK, let url = panel.url else { return }
        run { add(try String(contentsOf: url, encoding: .utf8), suggested: url.deletingPathExtension().lastPathComponent) }
    }
    func remove(_ target: Template) {
        let deletingSelection = target.id == selection
        guard !deletingSelection || confirmDraft() else { return }
        let alert = NSAlert()
        alert.messageText = "删除「\(target.name)」？"
        alert.informativeText = "已保存的内容将归档到历史版本。"
        alert.addButton(withTitle: "删除").hasDestructiveAction = true
        alert.addButton(withTitle: "取消")
        guard alert.runModal() == .alertFirstButtonReturn else { return }
        run {
            guard deletingSelection else {
                try library.delete(target.id)
                return
            }
            guard let replacement = state.templates.first(where: { $0.kind == kind && $0.id != selection }) else { return }
            let next = state.defaults[kind] == selection ? replacement.id : state.defaults[kind] ?? replacement.id
            let body = try library.text(next)
            try library.delete(selection)
            selection = next
            selections[kind] = next
            missing = false
            original = body
            draft = body
            preview = true
        }
    }
    func refresh() {
        guard !dirty else { return }
        guard let latest = try? library.text(selection) else { missing = true; return }
        missing = false
        guard original != latest else { return }
        original = latest
        draft = latest
    }
}

#if !TESTING
@main final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private var model: Model!
    private var window: NSWindow!
    private var status: NSStatusItem!
    static func main() {
        let app = NSApplication.shared
        let delegate = AppDelegate()
        app.delegate = delegate
        app.setActivationPolicy(.regular)
        withExtendedLifetime(delegate) { app.run() }
    }
    func applicationDidFinishLaunching(_ notification: Notification) {
        do {
            model = try Model(Library(home: FileManager.default.homeDirectoryForCurrentUser))
        } catch {
            NSAlert(error: error).runModal()
            NSApp.terminate(nil)
            return
        }
        installMenus()
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1020, height: 710), styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView], backing: .buffered, defer: false)
        window.title = "Prompt Switch"
        window.titlebarAppearsTransparent = true
        window.titleVisibility = .hidden
        window.isMovableByWindowBackground = false
        window.isReleasedWhenClosed = false
        window.contentView = NSHostingView(rootView: Workspace(model: model).ignoresSafeArea())
        window.minSize = NSSize(width: 855, height: 590)
        window.center()
        window.setFrameAutosaveName("PromptSwitchWindow")
        showWindow()
    }
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        model?.confirmDraft() == false ? .terminateCancel : .terminateNow
    }
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        showWindow()
        return true
    }
    func applicationDidBecomeActive(_ notification: Notification) { model?.refresh() }
    @objc func showWindow() {
        NSApp.activate(ignoringOtherApps: true)
        window?.makeKeyAndOrderFront(nil)
    }
    @objc func save() { model.save() }
    @objc func add() { model.add() }
    @objc func manage() { showWindow(); model.managingKind = model.kind }
    @objc func stop() { model.stopAll() }
    @objc func pick(_ sender: NSMenuItem) {
        guard let kind = Kind(rawValue: sender.representedObject as? String ?? "") else { return }
        let id = sender.identifier.flatMap { UUID(uuidString: $0.rawValue) }
        if id != nil && !model.state.bindings.contains(where: { $0.kind == kind }) { showWindow() }
        model.activate(kind, id)
    }
    private func installMenus() {
        let bar = NSMenu()
        func menu(_ title: String) -> NSMenu {
            let node = bar.addItem(withTitle: title, action: nil, keyEquivalent: "")
            let sub = NSMenu(title: title)
            node.submenu = sub
            return sub
        }
        let app = menu("Prompt Switch")
        app.addItem(withTitle: "管理 Agent…", action: #selector(manage), keyEquivalent: ",")
        app.addItem(withTitle: "隐藏 Prompt Switch", action: #selector(NSApplication.hide(_:)), keyEquivalent: "h")
        app.addItem(withTitle: "退出 Prompt Switch", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        let file = menu("文件")
        file.addItem(withTitle: "新建模板", action: #selector(add), keyEquivalent: "n")
        file.addItem(withTitle: "保存", action: #selector(save), keyEquivalent: "s")
        file.addItem(withTitle: "关闭窗口", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        let edit = menu("编辑")
        for (title, action, key) in [("撤销", "undo:", "z"), ("重做", "redo:", "Z"), ("剪切", "cut:", "x"), ("复制", "copy:", "c"), ("粘贴", "paste:", "v"), ("全选", "selectAll:", "a")] {
            edit.addItem(withTitle: title, action: Selector(action), keyEquivalent: key)
        }
        NSApp.mainMenu = bar
        status = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        status.button?.image = NSImage(systemSymbolName: "switch.2", accessibilityDescription: "Prompt Switch")
        status.menu = NSMenu()
        status.menu?.delegate = self
    }
    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        menu.addItem(withTitle: "打开 Prompt Switch", action: #selector(showWindow), keyEquivalent: "").target = self
        for kind in Kind.allCases {
            menu.addItem(.separator())
            menu.addItem(.sectionHeader(title: kind.title))
            func option(_ name: String, _ id: UUID?) {
                let entry = menu.addItem(withTitle: name, action: #selector(pick(_:)), keyEquivalent: "")
                entry.representedObject = kind.rawValue
                entry.identifier = id.map { NSUserInterfaceItemIdentifier($0.uuidString) }
                entry.state = model.state.active[kind] == id ? .on : .off
                entry.target = self
            }
            option(kind.off, nil)
            for template in model.state.templates where template.kind == kind { option(template.name, template.id) }
        }
        menu.addItem(.separator())
        menu.addItem(withTitle: "全部停用", action: #selector(stop), keyEquivalent: "").target = self
        menu.addItem(withTitle: "管理 Agent…", action: #selector(manage), keyEquivalent: "").target = self
        menu.addItem(withTitle: "退出", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "")
    }
}
#endif

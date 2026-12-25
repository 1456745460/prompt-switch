import SwiftUI

struct Agents: View {
    @Bindable var model: Model
    @Environment(\.dismiss) private var dismiss
    @State var kind: Kind
    @State private var agent: Agent = .pi
    @State private var errors: [Agent: String] = [:]
    @State private var report = ""
    private var lib: Library { model.library }
    private var record: BindingRecord? { model.state.binding(agent, kind) }
    private var path: String? { lib.path(agent, kind) }
    private var wrapper: Bool { kind == .system && agent.command != nil }
    private var config: Bool { kind == .system && agent == .codex }
    private var existing: Bool {
        guard let path else { return false }
        return (try? Snapshot.read(lib.home.appendingPathComponent(path))) != .missing
    }
    private func refresh() {
        report = ""
        errors = [:]
        for entry in model.state.bindings where entry.kind == kind {
            do { try lib.inspect(entry) } catch { errors[entry.agent] = error.localizedDescription }
        }
    }
    private func detected(_ agent: Agent) -> Bool {
        FileManager.default.fileExists(atPath: lib.home.appendingPathComponent(agent.folder).path)
    }
    private var detail: String {
        if wrapper { return "通过下方命令启动，自动传入当前系统提示词。停用后命令直接启动原 CLI。" }
        if config { return "管理 config.toml 的顶层 model_instructions_file。停用时移除该项。" }
        if kind == .system { return "启用时建立符号链接，停用时移除该文件，让 Agent 读取内置提示词。" }
        return "启用时将全局规则链接到共享模板，停用时撤下该文件。其他规则文件仍可生效。"
    }
    private func toggle() {
        let connecting = record == nil
        let title = (connecting ? "接入 " : "解除接管 ") + agent.rawValue + " 的" + kind.title + "？"
        let active = model.state.template(model.state.active[kind])
        let action: String
        if connecting {
            if wrapper { action = "将创建专用启动命令。" }
            else {
                action = (existing ? "原件会先备份。" : "") + (active.map { "将应用「\($0.name)」。" } ?? "当前处于停用状态，接入后会立即撤下该提示词入口。")
            }
        } else { action = "将还原接入前的文件或配置，移除本工具创建的入口。" }
        let details = "~/\(path ?? "")\n\n" + action + "\n\n" + detail
        if connecting, kind == .system, let active {
            guard Model.confirmRisk(title: "接入 \(agent.rawValue) 并用「\(active.name)」覆盖系统提示词？",
                                    details: details, action: "接入并覆盖") else { return }
        } else {
            let alert = NSAlert()
            alert.messageText = title
            alert.informativeText = details
            alert.addButton(withTitle: connecting ? "确认接入" : "恢复并解除")
            alert.addButton(withTitle: "取消")
            guard alert.runModal() == .alertFirstButtonReturn else { return }
        }
        model.run {
            if connecting { try lib.connect(agent, kind) }
            else { try lib.disconnect(agent, kind) }
        }
        refresh()
    }
    private func importOriginal() {
        guard let path else { return }
        model.run {
            let url = lib.home.appendingPathComponent(path)
            let saved = try record.map { try lib.original($0) } ?? Snapshot.read(url)
            let text: String
            switch saved {
            case let .link(destination):
                text = try String(contentsOf: URL(fileURLWithPath: destination, relativeTo: url.deletingLastPathComponent()), encoding: .utf8)
            case .file:
                guard let contents = saved.contents else { throw Problem("文件需要使用 UTF-8 编码。") }
                text = contents
            case .missing: throw Problem("接入前没有原始文件。")
            }
            model.add(text, suggested: agent.rawValue + " 原始规则", tab: kind)
        }
    }
    var body: some View {
        VStack(spacing: 18) {
            HStack {
                Text("管理 Agent").font(.title2.bold())
                Spacer()
                Picker("类型", selection: $kind) {
                    ForEach(Kind.allCases) { tab in Text(tab.title).tag(tab) }
                }.labelsHidden().pickerStyle(.segmented).frame(width: 354)
            }
            HStack(spacing: 0) {
                VStack(spacing: 4) {
                    ForEach(Agent.allCases) { option in
                        Button { agent = option } label: {
                            HStack {
                                Text(option.rawValue)
                                Spacer()
                                if errors[option] != nil {
                                    Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.orange)
                                } else if model.state.binding(option, kind) != nil {
                                    Image(systemName: "checkmark.circle.fill").foregroundStyle(Color.pine)
                                } else if !detected(option) { Text("未发现").font(.caption).foregroundStyle(.secondary) }
                            }.padding(.horizontal, 10).frame(height: 37)
                                .background(Color.coral.opacity(agent == option ? 0.13 : 0), in: RoundedRectangle(cornerRadius: 8))
                                .contentShape(Rectangle())
                        }.buttonStyle(.plain)
                    }
                    Spacer(minLength: 0)
                }.padding(10).frame(width: 180)
                Divider()
                VStack(alignment: .leading, spacing: 13) {
                    HStack {
                        Text(agent.rawValue).font(.title3.bold())
                        Spacer()
                        Text(record == nil ? "未接入" : errors[agent] == nil ? "已接入" : "需检查").foregroundStyle(.secondary)
                    }
                    if let path {
                        Text("~/" + path).font(.system(.callout, design: .monospaced)).textSelection(.enabled)
                        Text(detail).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                        Divider()
                        if let error = errors[agent] {
                            Text(error).font(.callout).foregroundStyle(.orange).textSelection(.enabled)
                        } else {
                            Text("当前选择　" + (model.state.template(model.state.active[kind])?.name ?? "停用"))
                            if record == nil && existing && !wrapper {
                                Text("已有配置 · 接入时自动备份").foregroundStyle(.secondary)
                            }
                            if wrapper && record != nil {
                                Button("复制启动命令") {
                                    NSPasteboard.general.clearContents()
                                    NSPasteboard.general.setString("~/" + path, forType: .string)
                                }
                            }
                        }
                        Spacer(minLength: 0)
                        HStack {
                            if !wrapper && !config && (existing || record != nil) {
                                Button("导入原件…", action: importOriginal).buttonStyle(Press())
                            }
                            Spacer()
                            Button(record == nil ? "接入…" : "恢复并解除…", action: toggle).buttonStyle(Press(filled: record == nil))
                        }
                    } else {
                        Text("此 Agent 支持接入追加提示词。").foregroundStyle(.secondary)
                        Spacer()
                    }
                }.padding(20).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }.frame(height: 340).background(.background, in: RoundedRectangle(cornerRadius: 13))
            HStack {
                Button("检查连接", systemImage: "arrow.clockwise") {
                    refresh()
                    let count = model.state.bindings.filter { $0.kind == kind }.count
                    report = count == 0 ? "当前分类尚未接入" : "\(count - errors.count) 个正常，\(errors.count) 个异常"
                }
                Button("打开数据目录") { NSWorkspace.shared.open(lib.disk.root) }
                Text(report).foregroundStyle(.secondary).font(.caption)
                Spacer()
                Button("完成") { dismiss() }.keyboardShortcut(.defaultAction)
            }
        }.padding(24).frame(width: 690).tint(.coral)
            .onAppear { refresh() }.onChange(of: kind) { refresh() }
    }
}

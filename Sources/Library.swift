import Foundation

enum Kind: String, Codable, CaseIterable, Identifiable {
    case append, system
    var id: Self { self }
    var title: String { self == .append ? "追加提示词（推荐）" : "覆盖系统提示词（高级）" }
    var summary: String {
        self == .append ? "保留 Agent 内置提示词，追加个人规则。" : "用所选模板替换 Agent 的基础提示词，可能改变工具使用和编码行为。"
    }
    var file: String { self == .system ? "SYSTEM.md" : "APPEND_SYSTEM.md" }
    var off: String { self == .system ? "使用内置提示词" : "不追加提示词" }
}

enum Agent: String, Codable, CaseIterable, Identifiable {
    case pi = "Pi", omp = "OMP", codex = "Codex", grok = "Grok", claude = "Claude Code"
    case gemini = "Gemini CLI", opencode = "OpenCode"
    var id: Self { self }
    var folder: String {
        switch self {
        case .pi: return ".pi/agent"
        case .omp: return ".omp/agent"
        case .codex: return ".codex"
        case .grok: return ".grok"
        case .claude: return ".claude"
        case .gemini: return ".gemini"
        case .opencode: return ".config/opencode"
        }
    }
    var command: String? {
        switch self {
        case .grok: return "grok"
        case .claude: return "claude"
        case .gemini: return "gemini"
        default: return nil
        }
    }
    func path(_ kind: Kind) -> String? {
        if kind == .system, let command { return ".prompt-switch/bin/ps-" + command }
        switch (self, kind) {
        case (.pi, _), (.omp, _): return folder + "/" + kind.file
        case (.codex, .system): return folder + "/config.toml"
        case (.codex, .append), (.opencode, .append): return folder + "/AGENTS.md"
        case (.grok, .append): return folder + "/rules/global.md"
        case (.claude, .append): return folder + "/CLAUDE.md"
        case (.gemini, .append): return folder + "/GEMINI.md"
        default: return nil
        }
    }
}

struct Template: Identifiable, Codable, Equatable {
    let id: UUID
    let kind: Kind
    var name: String
    var icon: String
}

struct BindingRecord: Codable {
    let agent: Agent
    let kind: Kind
    let path: String
    let backup: UUID
}

struct LibraryState: Codable {
    var templates: [Template] = []
    var defaults: [Kind: UUID] = [:]
    var active: [Kind: UUID] = [:]
    var bindings: [BindingRecord] = []
    func binding(_ agent: Agent, _ kind: Kind) -> BindingRecord? {
        bindings.first { $0.agent == agent && $0.kind == kind }
    }
    func template(_ id: UUID?) -> Template? { templates.first { $0.id == id } }
}

// Edit the single top-level Codex key while preserving unrelated settings and comments.
private struct CodexConfig {
    var lines: [String]
    var index: Int?
    var mode = 0o600
    let newline: String
    var override: String? { index.map { lines[$0] } }

    init(_ source: Snapshot) throws {
        let text: String
        if source == .missing { text = "" }
        else if case let .file(_, value) = source, let contents = source.contents {
            text = contents
            mode = value
        } else { throw Problem("Codex 需要普通 UTF-8 config.toml 文件。") }
        newline = text.contains("\r\n") ? "\r\n" : "\n"
        lines = text.components(separatedBy: newline)
        for (i, line) in lines.enumerated() {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("[") { break }
            if trimmed.hasPrefix("#") { continue }
            if trimmed.contains("\"\"\"") || trimmed.contains("'''") {
                throw Problem("Codex 顶层含多行字符串，无法安全编辑，请手动配置。")
            }
            let key = trimmed.prefix { $0 != "=" }.trimmingCharacters(in: .whitespaces)
            if key.trimmingCharacters(in: CharacterSet(charactersIn: "\"'")) == "model_instructions_file" {
                guard index == nil, trimmed.contains("=") else { throw Problem("请检查 Codex 的 model_instructions_file 设置。") }
                index = i
            }
        }
    }

    func replace(_ entry: String?, at preferred: Int? = nil) -> Snapshot {
        var lines = self.lines
        if let index { lines.remove(at: index) }
        if let entry {
            let position = min(preferred ?? 0, lines.firstIndex { $0.trimmingCharacters(in: .whitespaces).hasPrefix("[") } ?? lines.count)
            lines.insert(entry, at: position)
        }
        return .text(lines.joined(separator: newline), mode: mode)
    }
}

final class Library {
    let home: URL
    let disk: Disk
    private(set) var state = LibraryState()
    private var metadata = Snapshot.missing

    init(home: URL) throws {
        self.home = home
        disk = Disk(root: home.appendingPathComponent(".prompt-switch"))
        metadata = try disk.locked {
            try disk.recover()
            return try Snapshot.read(disk.config)
        }
        if case let .file(data, _) = metadata {
            state = try JSONDecoder().decode(LibraryState.self, from: data)
            for kind in Kind.allCases {
                guard state.template(state.defaults[kind])?.kind == kind,
                      state.active[kind] == nil || state.template(state.active[kind])?.kind == kind else {
                    throw Problem("模板索引异常，请检查 \(disk.config.path)")
                }
            }
        } else if metadata == .missing {
            try populate()
        } else { throw Problem("请检查模板索引 \(disk.config.path)") }
    }

    func templateURL(_ id: UUID) -> URL { disk.root.appendingPathComponent("templates/\(id).md") }
    func activeURL(_ kind: Kind) -> URL { disk.root.appendingPathComponent("active/" + kind.file) }
    private func backupURL(_ record: BindingRecord) -> URL {
        disk.root.appendingPathComponent("backups/\(record.backup).json")
    }
    func path(_ agent: Agent, _ kind: Kind) -> String? {
        if let record = state.binding(agent, kind) { return record.path }
        let override = ".codex/AGENTS.override.md"
        if agent == .codex && kind == .append && FileManager.default.fileExists(atPath: home.appendingPathComponent(override).path) {
            return override
        }
        return agent.path(kind)
    }
    func text(_ id: UUID) throws -> String {
        guard let text = try Snapshot.read(templateURL(id)).contents else { throw Problem("模板已丢失或编码异常，请检查模板目录。") }
        return text
    }
    private func commit(_ next: LibraryState, _ changes: [Change] = []) throws {
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        let updated = Snapshot.file(try encoder.encode(next), 0o600)
        try disk.commit(changes + [Change(url: disk.config, before: metadata, after: updated)])
        state = next
        metadata = updated
    }

    private func populate() throws {
        let examples: [(Kind, String, String, String)] = [
            (.system, "日常开发", "terminal", "# 角色\n\n你是一名经验丰富的软件工程师，擅长编写清晰、可靠、易维护的代码。\n\n# 工作方式\n\n- 先阅读相关代码，理解需求和项目约定。\n- 优先复用已有实现，将改动控制在任务范围内。\n- 完成后运行相关测试，并说明验证结果。\n\n# 沟通\n\n使用中文交流，保留准确的英文技术术语。"),
            (.system, "代码审查", "magnifyingglass", "你是一名代码审查者。按严重程度列出可复现的缺陷，标明文件位置、触发条件和修复建议。区分已验证的问题和推测。"),
            (.system, "技术写作", "pencil.line", "你是一名技术编辑。先确定目标读者，再用简洁的语言解释概念。示例应可直接运行，明确标注前置条件。"),
            (.append, "中文交流", "character.bubble", "使用简体中文回答。保留代码、命令、路径和专有名词的原文。"),
            (.append, "精简回答", "text.alignleft", "先给结论，再给必要的理由和操作步骤。避免重复。"),
            (.append, "测试规范", "checkmark.seal", "修复问题时先复现，再修改。完成后报告实际执行的检查、结果和未验证项。")
        ]
        var next = state
        var changes: [Change] = []
        for (kind, name, icon, text) in examples {
            let id = UUID()
            next.templates.append(Template(id: id, kind: kind, name: name, icon: icon))
            if next.defaults[kind] == nil { next.defaults[kind] = id }
            changes.append(Change(url: templateURL(id), before: .missing, after: .text(text)))
        }
        try commit(next, changes)
    }

    private func validated(_ name: String, kind: Kind, except id: UUID? = nil) throws -> String {
        let value = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !value.isEmpty, !state.templates.contains(where: { $0.kind == kind && $0.id != id && $0.name == value }) else {
            throw Problem("请输入一个未使用的模板名称。")
        }
        return value
    }
    func add(_ kind: Kind, _ name: String, _ body: String) throws -> UUID {
        var next = state
        let id = UUID()
        next.templates.append(Template(id: id, kind: kind, name: try validated(name, kind: kind), icon: "doc.text"))
        try commit(next, [Change(url: templateURL(id), before: .missing, after: .text(body))])
        return id
    }
    func rename(_ item: Template, _ name: String) throws {
        var next = state
        guard let i = next.templates.firstIndex(of: item) else { return }
        next.templates[i].name = try validated(name, kind: item.kind, except: item.id)
        try commit(next)
    }
    func setDefault(_ id: UUID) throws {
        guard let item = state.template(id) else { return }
        var next = state
        next.defaults[item.kind] = id
        try commit(next)
    }
    func reorder(_ kind: Kind, ids: [UUID]) throws {
        let slots = state.templates.indices.filter { state.templates[$0].kind == kind }
        let current = slots.map { state.templates[$0] }
        guard ids.count == slots.count, Set(ids) == Set(current.map(\.id)) else {
            throw Problem("模板列表已变化，请重新拖动。")
        }
        guard ids != current.map(\.id) else { return }
        let byID = Dictionary(uniqueKeysWithValues: current.map { ($0.id, $0) })
        var next = state
        for (slot, id) in zip(slots, ids) {
            next.templates[slot] = byID[id]!
        }
        try commit(next)
    }
    func delete(_ id: UUID) throws {
        guard let item = state.template(id) else { return }
        var next = state
        next.templates.removeAll { $0.id == id }
        guard let first = next.templates.first(where: { $0.kind == item.kind }), state.active[item.kind] != id else {
            throw Problem("请保留至少一个模板。删除启用中的模板前请先停用。")
        }
        if next.defaults[item.kind] == id { next.defaults[item.kind] = first.id }
        let source = templateURL(id)
        let old = try Snapshot.read(source)
        let archive = disk.root.appendingPathComponent("history/\(id)/deleted.md")
        try commit(next, [Change(url: archive, before: .missing, after: old), Change(url: source, before: old, after: .missing)])
    }
    func save(_ id: UUID, _ body: String, original: String? = nil) throws {
        guard state.template(id) != nil else { throw Problem("找不到模板。") }
        if state.active.values.contains(id) && body.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            throw Problem("启用中的模板需要有内容。要使用 Agent 默认值，请先停用。")
        }
        let url = templateURL(id)
        let old = try Snapshot.read(url)
        guard let previous = old.contents, original == nil || original == previous else { throw Problem("模板已在外部修改。请复制草稿后重新载入。") }
        guard previous != body else { return }
        let history = disk.root.appendingPathComponent("history/\(id)/\(UUID()).md")
        try commit(state, [Change(url: history, before: .missing, after: old), Change(url: url, before: old, after: .text(body))])
    }

    func connect(_ agent: Agent, _ kind: Kind) throws {
        guard state.binding(agent, kind) == nil, let path = path(agent, kind) else { return }
        let record = BindingRecord(agent: agent, kind: kind, path: path, backup: UUID())
        let url = home.appendingPathComponent(path)
        let original = try Snapshot.read(url)
        let backup = Change(url: backupURL(record), before: .missing, after: .file(try JSONEncoder().encode(original), 0o600))
        let change = try endpoint(record, original: original, connecting: true, enabled: state.active[kind] != nil)
        var next = state
        next.bindings.append(record)
        try commit(next, [backup, change])
    }
    func original(_ record: BindingRecord) throws -> Snapshot {
        try JSONDecoder().decode(Snapshot.self, from: Data(contentsOf: backupURL(record)))
    }
    func disconnect(_ agent: Agent, _ kind: Kind) throws {
        guard let record = state.binding(agent, kind) else { return }
        let change = try endpoint(record, original: original(record), enabled: nil)
        var next = state
        next.bindings.removeAll { $0.backup == record.backup }
        try commit(next, [change])
    }

    private func endpoint(_ record: BindingRecord, original: Snapshot? = nil, connecting: Bool = false, enabled: Bool?) throws -> Change {
        let url = home.appendingPathComponent(record.path)
        let current = try Snapshot.read(url)
        let source = activeURL(record.kind).path
        let wasEnabled = state.active[record.kind] != nil
        let conflict = Problem("\(record.agent.rawValue) 的配置已在外部修改，请检查：\n\(url.path)")
        if connecting && current != original { throw conflict }
        let result: Snapshot
        if record.agent == .codex && record.kind == .system {
            let config = try CodexConfig(current)
            let escaped = String(decoding: try JSONEncoder().encode(source), as: UTF8.self).replacingOccurrences(of: "\\/", with: "/")
            let key = "model_instructions_file = " + escaped
            guard connecting || config.override == (wasEnabled ? key : nil) else { throw conflict }
            if let enabled {
                result = current == .missing && !enabled ? .missing : config.replace(enabled ? key : nil)
            } else {
                let saved = try CodexConfig(original ?? .missing)
                if config.replace(nil) == saved.replace(nil) {
                    result = original ?? .missing
                } else {
                    result = config.replace(saved.override, at: saved.index)
                }
            }
        } else if record.kind == .system, let command = record.agent.command {
            let dispatch = record.agent == .gemini ? "GEMINI_SYSTEM_MD=\"$file\" exec gemini" : "exec \(command) --system-prompt-file \"$file\""
            let script = Snapshot.text("""
            #!/bin/sh
            file="$(dirname "$0")/../active/SYSTEM.md"
            if [ -s "$file" ]; then
                \(dispatch) "$@"
            fi
            exec \(command) "$@"

            """, mode: 0o700)
            guard current == (connecting ? .missing : script) else { throw conflict }
            result = enabled == nil ? .missing : script
        } else {
            let link = Snapshot.link(source)
            guard connecting || current == (wasEnabled ? link : .missing) else { throw conflict }
            result = enabled.map { $0 ? link : .missing } ?? original ?? .missing
        }
        return Change(url: url, before: current, after: result)
    }
    func inspect(_ record: BindingRecord) throws {
        _ = try endpoint(record, enabled: state.active[record.kind] != nil)
        let central = centralChange(record.kind, to: state.active[record.kind])
        try central.check()
        if let id = state.active[record.kind] { _ = try text(id) }
    }
    private func centralChange(_ kind: Kind, to id: UUID?) -> Change {
        func link(_ value: UUID?) -> Snapshot { value.map { .link(templateURL($0).path) } ?? .missing }
        return Change(url: activeURL(kind), before: link(state.active[kind]), after: link(id))
    }
    func activate(_ kind: Kind, _ id: UUID?) throws {
        if let id {
            guard state.template(id)?.kind == kind, try !text(id).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                throw Problem("请选择同一分类下有内容的模板。")
            }
        }
        try switchTemplates([kind], to: id)
    }
    func stopAll() throws { try switchTemplates(Kind.allCases, to: nil) }
    private func switchTemplates(_ kinds: [Kind], to id: UUID?) throws {
        var next = state
        var changes: [Change] = []
        for kind in kinds where state.active[kind] != id {
            let central = centralChange(kind, to: id)
            if id != nil { changes.append(central) }
            for record in state.bindings where record.kind == kind {
                changes.append(try endpoint(record, enabled: id != nil))
            }
            if id == nil { changes.append(central) }
            next.active[kind] = id
        }
        try commit(next, changes)
    }
}

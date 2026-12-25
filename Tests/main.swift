import Foundation

let testFiles = FileManager.default
let home = testFiles.temporaryDirectory.appendingPathComponent(UUID().uuidString)
defer { try? testFiles.removeItem(at: home) }
func url(_ path: String) -> URL { home.appendingPathComponent(path) }
func write(_ path: String, _ value: String) throws {
    try testFiles.createDirectory(at: url(path).deletingLastPathComponent(), withIntermediateDirectories: true)
    try value.write(to: url(path), atomically: true, encoding: .utf8)
}
func read(_ path: String) throws -> String { try String(contentsOf: url(path), encoding: .utf8) }
func absent(_ path: String) -> Bool {
    (try? testFiles.attributesOfItem(atPath: url(path).path)) == nil
}
func rejects(_ body: () throws -> Void) {
    do { try body(); fatalError("应拒绝该操作") } catch { }
}
func check(_ result: @autoclosure () throws -> Bool, line: Int = #line) throws {
    if try !result() {
        print("测试失败，行 \(line)")
        exit(1)
    }
}

let pi = ".pi/agent/SYSTEM.md"
let omp = ".omp/agent/SYSTEM.md"
let rules = ".grok/rules/global.md"
let config = ".codex/config.toml"
let original = "# user\nmodel_instructions_file = \"/tmp/custom.md\" # own\n[projects]\n"
try write(pi, "personal")
try write(config, original)
try write(".grok/previous.md", "previous")
try testFiles.createDirectory(at: url(".grok/rules"), withIntermediateDirectories: true)
try testFiles.createSymbolicLink(atPath: url(rules).path, withDestinationPath: "../previous.md")
var library = try Library(home: home)
try check(library.state.active.isEmpty && library.state.bindings.isEmpty)
try check(read(pi) == "personal")
let one = try library.add(.system, "第一份", "first")
let two = try library.add(.system, "第二份", "second")
let extra = try library.add(.append, "规则", "append")
try library.setDefault(one)
try library.connect(.pi, .system)
try check(absent(pi))
try library.connect(.omp, .system)
try library.connect(.grok, .append)
try library.connect(.codex, .system)
try check(!read(config).contains("model_instructions_file"))
try library.activate(.system, one)
try library.activate(.append, extra)
try check(read(pi) == "first" && read(omp) == "first" && read(rules) == "append")
try check(read(config).contains("/active/SYSTEM.md"))
try library.activate(.system, two)
try library.save(two, "changed")
try check(read(pi) == "changed" && read(omp) == "changed")
rejects { try library.save(two, "   ") }
rejects { try library.activate(.append, two) }
try library.activate(.system, nil)
try check(absent(pi) && absent(omp) && read(rules) == "append")
try library.activate(.system, two)
library = try Library(home: home)
try check(library.state.active[.system] == two && library.state.defaults[.system] == one)
try write(omp, "changed outside")
rejects { try library.stopAll() }
try check(read(omp) == "changed outside" && read(pi) == "changed" && read(rules) == "append")
try testFiles.removeItem(at: url(omp))
try testFiles.createSymbolicLink(at: url(omp), withDestinationURL: url(".prompt-switch/active/SYSTEM.md"))
try library.stopAll()
try check(absent(pi) && absent(omp) && absent(rules) && absent(".prompt-switch/active/SYSTEM.md"))
try library.disconnect(.pi, .system)
try library.disconnect(.grok, .append)
try library.disconnect(.codex, .system)
try check(read(pi) == "personal" && read(config) == original)
try check(testFiles.destinationOfSymbolicLink(atPath: url(rules).path) == "../previous.md")
try library.delete(one)
try check(library.state.defaults[.system] != one)
print("通过：首次启动、模板、双链切换、独立停用、全部停用、重启、冲突保护、原文件及相对软链接恢复")

let stale = try Library(home: home)
try library.rename(library.state.template(two)!, "修改后的名称")
rejects { try stale.activate(.system, two) }
try check(absent(omp))
try write(".prompt-switch/templates/\(two).md", "external")
rejects { try library.save(two, "new draft", original: "changed") }
try check(library.text(two) == "external")
try write(".codex/AGENTS.override.md", "higher priority")
try library.connect(.codex, .append)
try library.activate(.append, extra)
try check(read(".codex/AGENTS.override.md") == "append")
try library.disconnect(.codex, .append)
try check(read(".codex/AGENTS.override.md") == "higher priority")
try write(config, "model_instructions_file = \"/original\"")
try library.connect(.codex, .system)
try library.activate(.system, two)
try library.disconnect(.codex, .system)
try check(read(config) == "model_instructions_file = \"/original\"")
try write(config, "[other]\nkeep = true\n")
try library.connect(.codex, .system)
try write(config, read(config) + "added = true\n")
try library.stopAll()
try library.disconnect(.codex, .system)
try check(read(config) == "[other]\nkeep = true\nadded = true\n")
print("通过：外部修改、过期会话、Codex 优先级与其他配置保护")

let nested = url(".prompt-switch/failed/blocked.md")
try write(".prompt-switch/failed", "file instead of folder")
let prior = try Snapshot.read(url(pi))
rejects {
    try library.disk.commit([Change(url: url(pi), before: prior, after: .text("overwritten")),
                             Change(url: nested, before: .missing, after: .text("invalid"))])
}
try check(read(pi) == "personal")
let interrupted = [Change(url: url(pi), before: prior, after: .text("interrupted"))]
try JSONEncoder().encode(interrupted).write(to: url(".prompt-switch/pending.json"))
try Snapshot.text("interrupted").install(at: url(pi))
library = try Library(home: home)
try check(read(pi) == "personal" && absent(".prompt-switch/pending.json"))
print("通过：批量失败保护、启动恢复中断事务")

func runWrapper(_ url: URL) throws -> String {
    let task = Process()
    task.executableURL = url
    task.environment = ["PATH": home.appendingPathComponent("commands").path + ":/usr/bin:/bin"]
    task.arguments = ["one argument"]
    let output = Pipe()
    task.standardOutput = output
    try task.run()
    task.waitUntilExit()
    try check(task.terminationStatus == 0)
    return String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
}
for agent in [Agent.grok, .claude, .gemini] {
    let command = url("commands/" + agent.command!)
    try Snapshot.text("""
    #!/bin/sh
    if [ -n "$GEMINI_SYSTEM_MD" ]; then cat "$GEMINI_SYSTEM_MD"; fi
    if [ "$1" = "--system-prompt-file" ]; then cat "$2"; shift 2; fi
    printf '%s-%s' "$#" "$1"
    """, mode: 0o700).install(at: command)
    try library.connect(agent, .system)
    let wrapper = url(".prompt-switch/bin/ps-" + agent.command!)
    try check(testFiles.isExecutableFile(atPath: wrapper.path))
    try library.activate(.system, two)
    try check(runWrapper(wrapper) == "external1-one argument")
    try library.stopAll()
    try check(runWrapper(wrapper) == "1-one argument")
    try library.disconnect(agent, .system)
    try check(!testFiles.fileExists(atPath: wrapper.path))
}
for agent in [Agent.pi, .omp, .claude, .gemini, .opencode] {
    try library.connect(agent, .append)
    try library.activate(.append, extra)
    try check(read(agent.path(.append)!) == "append")
    try library.stopAll()
    try check(absent(agent.path(.append)!))
    try library.disconnect(agent, .append)
}
print("通过：三个 CLI 启动入口和其余五个 Agent 的追加文件")

let last = try library.add(.system, "用于验证长标题显示效果的系统提示词模板", "last")
try library.activate(.system, two)
try library.setDefault(last)
let systemIDs = library.state.templates.filter { $0.kind == .system }.map(\.id)
let appendIDs = library.state.templates.filter { $0.kind == .append }.map(\.id)
let reordered = [last] + Array(systemIDs.dropLast())
try library.reorder(.system, ids: reordered)
library = try Library(home: home)
try check(library.state.templates.filter { $0.kind == .system }.map(\.id) == reordered)
try check(library.state.templates.filter { $0.kind == .append }.map(\.id) == appendIDs)
try check(library.state.active[.system] == two && library.state.defaults[.system] == last)
try check(read(omp) == "external")
rejects { try library.reorder(.system, ids: [extra] + Array(systemIDs.dropLast())) }
rejects { try library.reorder(.system, ids: [two] + Array(systemIDs.dropLast())) }
rejects { try library.delete(two) }
try library.delete(last)
try check(read(".prompt-switch/history/\(last)/deleted.md") == "last")
try check(library.state.defaults[.system] == systemIDs.first && library.state.active[.system] == two)
try library.reorder(.append, ids: appendIDs.reversed())
library = try Library(home: home)
try check(library.state.templates.filter { $0.kind == .append }.map(\.id) == Array(appendIDs.reversed()))
for id in appendIDs.dropFirst() { try library.delete(id) }
rejects { try library.delete(appendIDs[0]) }
print("通过：跨分类独立排序、重启持久化、启用与默认状态、删除保护和归档")

do {
    let sandbox = url("activation")
    let lib = try Library(home: sandbox)
    try check(Kind.allCases == [.append, .system])
    let rules = lib.state.defaults[.append]!
    let custom = try lib.add(.append, "个人规则", "my rules")
    let first = lib.state.defaults[.system]!
    let second = try lib.add(.system, "自定义", "original")
    try lib.connect(.codex, .system)
    try lib.connect(.codex, .append)
    try lib.activate(.system, first)
    var prompts: [UUID] = []
    var approved = false
    let model = try Model(lib) { template, agents in
        precondition(agents == [.codex])
        prompts.append(template.id)
        return approved
    }
    try check(model.kind == .append && model.selection == rules)
    model.activate(.append, custom)
    let reopened = try Model(Library(home: sandbox))
    try check(reopened.kind == .append && reopened.selection == custom)
    try check(reopened.state.active[.system] == first && prompts.isEmpty)
    model.activate(.system, nil)
    try check(prompts.isEmpty && lib.state.active[.system] == nil)
    model.activate(.system, first) // 菜单栏可切换非当前分类
    try check(prompts == [first] && lib.state.active[.system] == nil)
    approved = true
    model.activate(.system, first)
    try check(lib.state.active[.system] == first)
    model.select(second)
    model.draft = "unsaved"
    approved = false
    model.activate(.system, second)
    try check(lib.state.active[.system] == first && model.dirty && lib.text(second) == "original")
    approved = true
    model.activate(.system, second)
    try check(lib.state.active[.system] == second && !model.dirty && lib.text(second) == "unsaved")
    model.stopAll()
    try check(prompts == [first, first, second, second] && lib.state.active.isEmpty)
    print("通过：默认展示追加、保留现有启用状态、跨分类启用与切换覆盖时确认、取消不写入")
}

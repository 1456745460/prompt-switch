import SwiftUI

// Keep window dragging local to the header, away from the template sort gesture.
private struct HeaderDragArea: NSViewRepresentable {
    final class DragView: NSView {
        override func mouseDown(with event: NSEvent) {
            window?.performDrag(with: event)
        }
    }

    func makeNSView(context: Context) -> DragView { DragView() }
    func updateNSView(_ view: DragView, context: Context) {}
}

struct Press: ButtonStyle {
    var filled = false
    @Environment(\.isEnabled) private var enabled
    @Environment(\.accessibilityReduceMotion) private var reduce
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.font(.system(size: 13, weight: .medium))
            .padding(.horizontal, 14).frame(height: 32)
            .foregroundStyle(filled ? Color.white : .primary)
            .background(filled ? Color.coral : .primary.opacity(0.065), in: RoundedRectangle(cornerRadius: 9))
            .opacity(enabled ? configuration.isPressed ? 0.7 : 1 : 0.45)
            .scaleEffect(configuration.isPressed && !reduce ? 0.96 : 1)
            .animation(reduce ? nil : .snappy(duration: 0.15), value: configuration.isPressed)
    }
}

struct Workspace: View {
    @Bindable var model: Model
    @Namespace private var tabs
    @State private var hover: UUID?
    @GestureState private var drag: RowDrag?
    private let rowHeight: CGFloat = 48
    private let rowSpacing: CGFloat = 4

    private struct RowDrag {
        let from: Int
        let to: Int
        let translation: CGFloat
    }
    @Environment(\.colorScheme) private var scheme
    private var paper: Color { scheme == .light ? .white : Color(white: 0.15) }
    private var selected: Bool { model.active?.id == model.selection }
    private var items: [Template] { model.state.templates.filter { $0.kind == model.kind } }
    private var live: String {
        if let active = model.active { return active.name }
        if model.connected == 0 { return "沿用 Agent 原有配置" }
        return model.kind.off
    }
    var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            HStack(spacing: 0) {
                sidebar.frame(width: 320)
                Divider()
                VStack(spacing: 12) {
                    banner
                    modeHint
                    editor
                }.padding(22).background(paper)
            }
        }
        .frame(minWidth: 855, minHeight: 590)
        .background(scheme == .light ? Color(red: 0.972, green: 0.969, blue: 0.96) : Color(white: 0.118))
        .tint(.coral)
        .sheet(item: $model.managingKind) { Agents(model: model, kind: $0) }
        .overlay(alignment: .bottom) {
            if !model.notice.isEmpty {
                Label(model.notice, systemImage: "checkmark.circle.fill")
                    .padding(.horizontal, 18).padding(.vertical, 11)
                    .foregroundStyle(.white).background(Color(white: 0.15), in: Capsule())
                    .shadow(color: .black.opacity(0.14), radius: 12, y: 3)
                    .padding(.bottom, 34).transition(.move(edge: .bottom).combined(with: .opacity))
                    .allowsHitTesting(false)
            }
        }
    }
    private var header: some View {
        HStack(spacing: 9) {
            Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 32, height: 32)
            Text("Prompt Switch").font(.system(size: 16, weight: .bold, design: .rounded))
            Spacer(minLength: 0)
            HStack(spacing: 2) {
                ForEach(Kind.allCases) { tab in
                    Button { model.switchTab(tab) } label: {
                        Label(tab.title, systemImage: tab == .system ? "square.stack.3d.up" : "text.badge.plus")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(model.kind == tab ? Color.primary : Color.secondary)
                            .padding(.horizontal, 11).frame(height: 32)
                            .background {
                                if model.kind == tab {
                                    RoundedRectangle(cornerRadius: 9).fill(paper)
                                        .shadow(color: .black.opacity(0.09), radius: 2, y: 1)
                                        .matchedGeometryEffect(id: "tab", in: tabs)
                                }
                            }.contentShape(Rectangle())
                    }.buttonStyle(.plain).help(tab.summary)
                }
            }.padding(3).background(.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 12))
            Spacer(minLength: 0)
            Button(action: model.stopAll) { Label("全部停用", systemImage: "power") }
                .buttonStyle(Press()).disabled(model.state.active.isEmpty)
                .help("停用两类提示词，保留 Agent 接入设置")
        }.padding(.leading, 81).padding(.trailing, 22).frame(height: 68)
            .background(HeaderDragArea())
    }
    private var modeHint: some View {
        HStack(spacing: 6) {
            if model.kind == .append && model.state.active[.system] != nil {
                Label("系统覆盖已开启。要恢复内置提示词，请先停用覆盖。", systemImage: "exclamationmark.triangle")
                Button("查看覆盖") { model.switchTab(.system) }.buttonStyle(.link)
            } else {
                Image(systemName: model.kind == .append ? "text.badge.plus" : "exclamationmark.triangle")
                    .foregroundStyle(model.kind == .append ? Color.pine : Color.orange)
                Text(model.kind.summary)
            }
            Spacer(minLength: 0)
        }.font(.callout).foregroundStyle(.secondary).padding(.horizontal, 4)
    }
    private var sidebar: some View {
        VStack(spacing: 0) {
            HStack {
                Text("模板库").font(.system(size: 14, weight: .semibold))
                Text(items.count.formatted()).foregroundStyle(.secondary).font(.callout)
                Spacer()
                Button { model.add() } label: {
                    Image(systemName: "plus").fontWeight(.medium).frame(width: 25,height: 25)
                        .background(.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 7))
                }.buttonStyle(.plain).help("新建模板  ⌘N")
            }.padding(.horizontal, 20).padding(.vertical, 19)
            ScrollView {
                let templates = items
                VStack(spacing: rowSpacing) {
                    ForEach(Array(templates.enumerated()), id: \.element.id) { index, item in
                        templateRow(item, index: index, templates: templates)
                    }
                }
                .padding(.horizontal, 10).padding(.vertical, 4)
            }.id(model.kind)
            Button(action: model.importFile) {
                Label("导入 Markdown", systemImage: "square.and.arrow.down").frame(maxWidth: .infinity, alignment: .leading).padding(20).contentShape(Rectangle())
            }.buttonStyle(.plain).foregroundStyle(.secondary)
            Divider().padding(.horizontal, 15)
            Button { model.managingKind = model.kind } label: {
                HStack(spacing: 12) {
                    Image(systemName: "point.3.connected.trianglepath.dotted").font(.title2)
                        .frame(width: 36, height: 36).background(paper, in: RoundedRectangle(cornerRadius: 10))
                    VStack(alignment: .leading, spacing: 4) {
                        Text("管理 Agent").fontWeight(.medium)
                        Text("已接入 \(Set(model.state.bindings.map(\.agent)).count) 个 Agent").font(.caption).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Image(systemName: "chevron.right").foregroundStyle(.secondary).font(.caption)
                }.padding(18).contentShape(Rectangle())
            }.buttonStyle(.plain).help("管理 Agent  ⌘,")
        }
    }
    private func rowDrag(from index: Int, delta: CGFloat, count: Int) -> RowDrag {
        let step = rowHeight + rowSpacing
        let translation = min(max(delta, -CGFloat(index) * step), CGFloat(count - 1 - index) * step)
        return RowDrag(from: index, to: index + Int((translation / step).rounded()), translation: translation)
    }

    private func rowOffset(_ index: Int) -> CGFloat {
        guard let drag else { return 0 }
        if drag.from == index { return drag.translation }
        if drag.from < index && index <= drag.to { return -(rowHeight + rowSpacing) }
        if drag.to <= index && index < drag.from { return rowHeight + rowSpacing }
        return 0
    }

    private func sortGesture(_ index: Int, templates: [Template]) -> some Gesture {
        DragGesture(minimumDistance: 5, coordinateSpace: .global)
            .updating($drag) { value, state, _ in
                state = rowDrag(from: index, delta: value.translation.height, count: templates.count)
            }
            .onEnded { value in
                let move = rowDrag(from: index, delta: value.translation.height, count: templates.count)
                guard move.from != move.to else { return }
                var ids = templates.map(\.id)
                let id = ids.remove(at: move.from)
                ids.insert(id, at: move.to)
                model.run { try model.library.reorder(templates[index].kind, ids: ids) }
            }
    }

    private func templateRow(_ item: Template, index: Int, templates: [Template]) -> some View {
        let current = model.selection == item.id
        let hovering = hover == item.id
        let moving = drag?.from == index
        let active = model.active?.id == item.id
        let canDelete = !active && templates.count > 1
        return HStack(spacing: 7) {
            HStack(spacing: 7) {
                Image(systemName: hovering || moving ? "line.3.horizontal" : item.icon)
                    .frame(width: 20, height: 30)
                    .foregroundStyle(current ? Color.coral : .secondary)
                    .help("上下拖动排序")
                Text(item.name).fontWeight(current ? .semibold : .regular)
                    .lineLimit(2).fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading).help(item.name)
                if model.state.defaults[item.kind] == item.id {
                    Image(systemName: "star.fill").font(.system(size: 11)).foregroundStyle(.orange).help("默认模板")
                }
                if active {
                    Circle().fill(Color.pine).frame(width: 7, height: 7).help("启用中")
                }
            }
            .frame(height: rowHeight).contentShape(Rectangle())
            .gesture(sortGesture(index, templates: templates))
            .onTapGesture { if !current { model.select(item.id) } }
            if canDelete {
                Button(role: .destructive) { model.remove(item) } label: {
                    Image(systemName: "trash").frame(width: 22, height: 28).contentShape(Rectangle())
                }.buttonStyle(.plain).foregroundStyle(.secondary)
                    .help("删除「\(item.name)」").opacity(hovering ? 1 : 0)
                    .allowsHitTesting(hovering)
            }
        }
        .padding(.horizontal, 10)
        .background(current ? Color.coral.opacity(0.12) : Color.primary.opacity(hovering ? 0.045 : 0), in: RoundedRectangle(cornerRadius: 10))
        .background(moving ? paper : .clear, in: RoundedRectangle(cornerRadius: 10))
        .shadow(color: .black.opacity(moving ? 0.13 : 0), radius: 5, y: 2)
        .contentShape(Rectangle())
        .onHover { inside in
            if inside { hover = item.id }
            else if hovering { hover = nil }
        }
        .contextMenu {
            Button("设为默认") { model.run { try model.library.setDefault(item.id) } }
            Button("在 Finder 中显示") { NSWorkspace.shared.activateFileViewerSelecting([model.library.templateURL(item.id)]) }
            Divider()
            Button(active ? "停用后可删除" : "删除模板…", role: .destructive) { model.remove(item) }
                .disabled(!canDelete)
        }
        .offset(y: rowOffset(index))
        .animation(moving ? nil : model.motion, value: drag?.to)
        .zIndex(moving ? 1 : 0)
    }
    private var banner: some View {
        ZStack(alignment: .leading) {
            Landscape(daylight: model.active == nil ? 0 : 1)
                .animation(model.motion == nil ? nil : .easeInOut(duration: 0.6), value: model.active == nil)
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 6) {
                    Circle().fill(model.active == nil ? Color.secondary : Color.pine).frame(width: 7, height: 7)
                    Text(model.active == nil ? "已停用" : model.connected == 0 ? "仅本地" : "已启用").fontWeight(.medium)
                    Text("·  \(model.connected) 个 Agent 接入").foregroundStyle(.secondary)
                }.font(.system(size: 12))
                Text(live).font(.system(size: 23, weight: .bold)).lineLimit(1)
                    .contentTransition(.opacity).frame(maxWidth: 306, alignment: .leading)
                if model.active == nil || model.connected == 0 {
                    Button { model.managingKind = model.kind } label: {
                        HStack(spacing: 4) {
                            Text(model.connected == 0 ? "接入 Agent" : "管理接入范围")
                            Image(systemName: "arrow.up.right").font(.caption)
                        }.fontWeight(.medium)
                    }.buttonStyle(.plain)
                } else {
                    Button("停用当前模板") { model.activate(model.kind, nil) }.buttonStyle(.plain).underline()
                }
            }.padding(.leading, 24)
        }.frame(height: 132).clipShape(RoundedRectangle(cornerRadius: 16))
            .animation(model.motion, value: live)
    }
    private var editor: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Text(model.item.name).font(.system(size: 17, weight: .semibold)).lineLimit(1)
                if model.state.defaults[model.kind] == model.selection {
                    Text("默认").font(.caption).foregroundStyle(.secondary).padding(.horizontal, 7).padding(.vertical, 3)
                        .background(.primary.opacity(0.055), in: Capsule())
                }
                actions
                Spacer()
                Button { model.preview.toggle() } label: {
                    Label(model.preview ? "编辑" : "阅读", systemImage: model.preview ? "square.and.pencil" : "book")
                }.buttonStyle(Press()).fixedSize().disabled(model.missing)
                Button { model.activate(model.kind, selected ? nil : model.selection) } label: {
                    Label(selected ? "停用模板" : model.dirty ? "保存并启用" : "启用模板", systemImage: selected ? "pause.fill" : "play.fill")
                }.buttonStyle(Press(filled: !selected))
            }.padding(.horizontal, 20).frame(height: 62)
            Divider()
            Group {
                if model.missing {
                    ContentUnavailableView("无法读取模板", systemImage: "doc.badge.ellipsis", description: Text("请检查模板文件或切换到其他模板。仍可使用全部停用。"))
                } else if model.preview {
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: 7) {
                            let lines = model.draft.components(separatedBy: "\n")
                            ForEach(lines.indices, id: \.self) { i in
                                let line = lines[i]
                                let heading = line.hasPrefix("# ") || line.hasPrefix("## ")
                                let raw = heading ? String(line.drop(while: { $0 == "#" })) : line.hasPrefix("- ") ? "•  " + line.dropFirst(2) : line
                                Text((try? AttributedString(markdown: raw, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(raw))
                                    .font(heading ? .title3.bold() : .body).textSelection(.enabled)
                            }
                        }.frame(maxWidth: .infinity,alignment: .leading).padding(22)
                    }.id(model.selection)
                } else {
                    TextEditor(text: $model.draft).font(.system(size: 14)).lineSpacing(6)
                        .scrollContentBackground(.hidden).padding(.horizontal, 17).padding(.vertical, 15)
                        .autocorrectionDisabled().id(model.selection)
                }
            }.frame(maxWidth: .infinity, maxHeight: .infinity)
            Divider()
            HStack(spacing: 10) {
                Image(systemName: "doc.plaintext")
                Text("Markdown")
                Text("·")
                Text("\(model.draft.count) 字符").monospacedDigit()
                Spacer()
                Text(model.dirty ? "未保存" : "已保存")
                Button("保存  ⌘S") { model.save() }.buttonStyle(Press(filled: model.dirty)).disabled(!model.dirty)
            }.font(.callout).foregroundStyle(.secondary).padding(.horizontal, 18).frame(height: 54)
        }.background(paper).clipShape(RoundedRectangle(cornerRadius: 15))
            .overlay(RoundedRectangle(cornerRadius: 15).strokeBorder(Color.line))
    }
    private var actions: some View {
        Menu {
            Button("重命名…") {
                if let name = model.named("重命名模板", suggested: model.item.name) {
                    model.run { try model.library.rename(model.item, name) }
                }
            }
            Button("创建副本…") { model.add(model.draft, suggested: model.item.name + " 副本") }
            Button("设为默认") { model.run { try model.library.setDefault(model.selection) } }
            Divider()
            Button("在 Finder 中显示") { NSWorkspace.shared.activateFileViewerSelecting([model.library.templateURL(model.selection)]) }
            Button("查看历史文件") {
                let folder = model.library.disk.root.appendingPathComponent("history/\(model.selection)")
                if !NSWorkspace.shared.open(folder) { model.toast("还没有保存过旧版本") }
            }
            Button("从磁盘重新载入") { model.select(model.selection) }
            Divider()
            Button("删除…", role: .destructive) { model.remove(model.item) }.disabled(selected || items.count < 2)
        } label: { Image(systemName: "ellipsis.circle").font(.system(size: 15)) }
        .menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize().help("模板操作")
    }
}

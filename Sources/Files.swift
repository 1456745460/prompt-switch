import Foundation
import Darwin

struct Problem: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

private let fm = FileManager.default

// Preserve link destinations literally, including relative and dangling links.
enum Snapshot: Codable, Equatable {
    case missing
    case file(Data, Int)
    case link(String)

    static func text(_ string: String, mode: Int = 0o600) -> Self {
        .file(Data(string.utf8), mode)
    }

    var contents: String? {
        guard case let .file(data, _) = self else { return nil }
        return String(data: data, encoding: .utf8)
    }

    static func read(_ url: URL) throws -> Self {
        let attrs: [FileAttributeKey: Any]
        do {
            attrs = try fm.attributesOfItem(atPath: url.path)
        } catch CocoaError.fileReadNoSuchFile { return .missing }
        switch attrs[.type] as? FileAttributeType {
        case .typeSymbolicLink:
            return .link(try fm.destinationOfSymbolicLink(atPath: url.path))
        case .typeRegular:
            return .file(try Data(contentsOf: url), attrs[.posixPermissions] as? Int ?? 0o600)
        default:
            throw Problem("仅支持普通文件和符号链接：\(url.path)")
        }
    }

    func install(at url: URL) throws {
        if self == .missing {
            guard unlink(url.path) == 0 else { throw POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO) }
            return
        }
        let folder = url.deletingLastPathComponent()
        try fm.createDirectory(at: folder, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let tmp = folder.appendingPathComponent(".switch-" + UUID().uuidString)
        defer { try? fm.removeItem(at: tmp) }
        switch self {
        case let .file(data, mode):
            guard fm.createFile(atPath: tmp.path, contents: data, attributes: [.posixPermissions: mode]) else {
                throw Problem("无法写入 \(url.path)")
            }
        case let .link(path):
            try fm.createSymbolicLink(atPath: tmp.path, withDestinationPath: path)
        case .missing: return
        }
        guard rename(tmp.path, url.path) == 0 else { throw POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO) }
    }
}

struct Change: Codable {
    let url: URL
    let before: Snapshot
    let after: Snapshot

    func check() throws {
        guard try Snapshot.read(url) == before else {
            throw Problem("文件已被外部修改，请检查后重试：\n\(url.path)")
        }
    }
}

struct Disk {
    let root: URL
    var config: URL { root.appendingPathComponent("config.json") }
    private var journal: URL { root.appendingPathComponent("pending.json") }

    func locked<T>(_ action: () throws -> T) throws -> T {
        try fm.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let fd = open(root.path, O_RDONLY)
        guard fd >= 0 else { throw Problem("无法打开 \(root.path)") }
        defer { close(fd) }
        guard flock(fd, LOCK_EX | LOCK_NB) == 0 else { throw Problem("另一个窗口正在保存，请稍后重试。") }
        return try action()
    }

    // The journal is removed only after every file, including config.json, is installed.
    func recover() throws {
        let entry = try Snapshot.read(journal)
        guard entry != .missing else { return }
        guard case let .file(data, _) = entry else { throw Problem("请检查事务记录 \(journal.path)") }
        let changes = try JSONDecoder().decode([Change].self, from: data)
        var conflicts: [String] = []
        for change in changes.reversed() {
            let current = try Snapshot.read(change.url)
            if current == change.after {
                try change.before.install(at: change.url)
            } else if current != change.before {
                conflicts.append(change.url.path)
            }
        }
        guard conflicts.isEmpty else { throw Problem("回滚遇到外部修改：\n" + conflicts.joined(separator: "\n")) }
        try fm.removeItem(at: journal)
    }

    func commit(_ changes: [Change]) throws {
        try locked {
            try recover()
            for change in changes { try change.check() }
            let updates = changes.filter { $0.before != $0.after }
            guard !updates.isEmpty else { return }
            try Snapshot.file(JSONEncoder().encode(updates), 0o600).install(at: journal)
            do {
                for change in updates {
                    try change.check()
                    try change.after.install(at: change.url)
                }
                try fm.removeItem(at: journal)
            } catch {
                try recover()
                throw error
            }
        }
    }
}

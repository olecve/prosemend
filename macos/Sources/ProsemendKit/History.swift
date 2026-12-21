import Combine
import Foundation

/// A request the app made: the text, the mode, and the result or the error.
public struct HistoryEntry: Identifiable, Equatable, Sendable {
    public let id: Int
    public let date: Date
    public let mode: String
    public let original: String
    public let result: Correction?
    public let error: String?

    /// How it went, as History shows it: "3 changes", "same", "kept",
    /// "error".
    public var outcome: String {
        guard let r = result else { return "error" }
        if r.rejected { return "kept" }
        if r.text == original { return "same" }
        let n = changeCount(wordDiff(original, r.text))
        return n == 1 ? "1 change" : "\(n) changes"
    }

    /// The start of the text, on one line.
    public var snippet: String {
        let line = original.split(whereSeparator: \.isNewline).joined(separator: " ")
        return line.count > 80 ? String(line.prefix(79)) + "…" : line
    }
}

/// HistoryStore keeps the requests of this run, newest first, in memory
/// only: it is gone when the app quits.
@MainActor
public final class HistoryStore: ObservableObject {
    @Published public private(set) var entries: [HistoryEntry] = []
    /// The entry shown in the window, if one was chosen.
    @Published public var selected: Int?
    private var next = 1
    private let limit: Int

    public init(limit: Int = 100) { self.limit = limit }

    @discardableResult
    public func add(mode: String, original: String, result: Correction?, error: String? = nil, date: Date = Date()) -> HistoryEntry {
        let e = HistoryEntry(id: next, date: date, mode: mode, original: original, result: result, error: error)
        next += 1
        entries.insert(e, at: 0)
        if entries.count > limit { entries.removeLast(entries.count - limit) }
        return e
    }

    public func clear() {
        entries = []
        selected = nil
    }
}

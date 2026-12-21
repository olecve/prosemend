import Testing
@testable import ProsemendKit

@MainActor @Test func historyKeepsTheNewestFirstUpToItsLimit() {
    let h = HistoryStore(limit: 2)
    h.add(mode: "fix", original: "teh cat", result: Correction(text: "the cat", changed: true))
    h.add(mode: "fix", original: "same", result: Correction(text: "same", changed: false))
    let last = h.add(mode: "polish", original: "x", result: nil, error: "no engine is ready")
    #expect(h.entries.map(\.id) == [3, 2])
    #expect(last.outcome == "error" && h.entries[1].outcome == "same")
    h.selected = 3
    h.clear()
    #expect(h.entries.isEmpty && h.selected == nil)
}

@Test func historyOutcomeAndSnippet() {
    let fixed = HistoryEntry(id: 1, date: .now, mode: "fix", original: "we was waiting\nfor answer",
                             result: Correction(text: "We were waiting\nfor an answer.", changed: true), error: nil)
    #expect(fixed.outcome == "2 changes")
    #expect(fixed.snippet == "we was waiting for answer")
    let kept = HistoryEntry(id: 2, date: .now, mode: "fix", original: "we pay 1000",
                            result: Correction(text: "we pay 1000", changed: false, rejected: true), error: nil)
    #expect(kept.outcome == "kept")
    let long = HistoryEntry(id: 3, date: .now, mode: "fix", original: String(repeating: "a", count: 100), result: nil, error: "x")
    #expect(long.snippet.count == 80 && long.snippet.hasSuffix("…"))
}

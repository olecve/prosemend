import Foundation

/// A piece of a word diff: text both have, or text only the old or the new
/// one has.
public enum DiffPart: Equatable, Sendable {
    case same(String)
    case removed(String)
    case added(String)
}

/// wordDiff shows how new differs from old, word by word, as one text: the
/// words of new, with the removed words of old in their place. Spaces and
/// line breaks come from new, so the result reads as new does.
///
///     wordDiff("teh cat", "the cat") == [.removed("teh"), .same(" "), .added("the"), .same(" cat")]
///
/// Texts too long to compare in good time come back whole, as added.
public func wordDiff(_ old: String, _ new: String, maxCells: Int = 4_000_000) -> [DiffPart] {
    let a = tokens(old), b = tokens(new)
    guard a.count * b.count <= maxCells else { return new.isEmpty ? [] : [.added(new)] }

    // The longest common subsequence of the words, from the end, so the
    // walk below goes forwards.
    var lcs = Array(repeating: Array(repeating: 0, count: b.count + 1), count: a.count + 1)
    for i in stride(from: a.count - 1, through: 0, by: -1) {
        for j in stride(from: b.count - 1, through: 0, by: -1) {
            lcs[i][j] = a[i].word == b[j].word ? lcs[i + 1][j + 1] + 1 : max(lcs[i + 1][j], lcs[i][j + 1])
        }
    }

    var parts: [DiffPart] = []
    func add(_ p: DiffPart) {
        // Neighbours of the same kind join, so a diff has as few parts as it can.
        // Removed or added words a space apart are one part: "[-we was-]".
        if parts.count >= 2, case let .same(gap) = parts[parts.count - 1], gap.allSatisfy(\.isWhitespace) {
            switch (parts[parts.count - 2], p) {
            case let (.removed(x), .removed(y)):
                parts.removeLast(2)
                parts.append(.removed(x + gap + y))
                return
            case let (.added(x), .added(y)):
                parts.removeLast(2)
                parts.append(.added(x + gap + y))
                return
            default: break
            }
        }
        switch (parts.last, p) {
        case let (.same(x)?, .same(y)): parts[parts.count - 1] = .same(x + y)
        case let (.removed(x)?, .removed(y)): parts[parts.count - 1] = .removed(x + y)
        case let (.added(x)?, .added(y)): parts[parts.count - 1] = .added(x + y)
        default: parts.append(p)
        }
    }
    var i = 0, j = 0
    // A removed word comes before the word that takes its place, with a
    // space after it: "teh the cat".
    while i < a.count || j < b.count {
        if i < a.count, j < b.count, a[i].word == b[j].word {
            add(.same(b[j].text))
            i += 1
            j += 1
        } else if i < a.count, j == b.count || lcs[i + 1][j] >= lcs[i][j + 1] {
            if let last = parts.last, !text(of: last).last!.isWhitespace { add(.same(" ")) }
            add(.removed(a[i].word))
            add(.same(" "))
            i += 1
        } else {
            add(.added(b[j].word))
            if !b[j].space.isEmpty { add(.same(b[j].space)) }
            j += 1
        }
    }
    // A trailing space after a removed last word is not in new.
    if case let .same(s)? = parts.last, s == " ", !new.hasSuffix(" ") { parts.removeLast() }
    return parts
}

/// sides is the diff as the dashboard shows it, as two texts: old with its
/// removed words marked, and new with its added words marked. Each keeps its
/// own spaces and line breaks.
///
///     sides("teh cat", "the cat") == ([.removed("teh"), .same(" cat")], [.added("the"), .same(" cat")])
///
/// Texts too long to compare in good time come back whole, unmarked.
public func sides(_ old: String, _ new: String, maxCells: Int = 4_000_000) -> (old: [DiffPart], new: [DiffPart]) {
    let a = tokens(old), b = tokens(new)
    guard a.count * b.count <= maxCells else {
        return (old.isEmpty ? [] : [.same(old)], new.isEmpty ? [] : [.same(new)])
    }
    var oldParts: [DiffPart] = [], newParts: [DiffPart] = []
    for step in align(a, b) {
        switch step {
        case let .same(i, j):
            join(&oldParts, .same(a[i].text))
            join(&newParts, .same(b[j].text))
        case let .removed(i):
            join(&oldParts, .removed(a[i].word))
            join(&oldParts, .same(a[i].space))
        case let .added(j):
            join(&newParts, .added(b[j].word))
            join(&newParts, .same(b[j].space))
        }
    }
    return (oldParts, newParts)
}

private enum Step {
    case same(Int, Int)
    case removed(Int)
    case added(Int)
}

/// align walks the longest common subsequence of a's and b's words; a
/// removed word comes before the word that takes its place.
private func align(_ a: [Token], _ b: [Token]) -> [Step] {
    var lcs = Array(repeating: Array(repeating: 0, count: b.count + 1), count: a.count + 1)
    for i in stride(from: a.count - 1, through: 0, by: -1) {
        for j in stride(from: b.count - 1, through: 0, by: -1) {
            lcs[i][j] = a[i].word == b[j].word ? lcs[i + 1][j + 1] + 1 : max(lcs[i + 1][j], lcs[i][j + 1])
        }
    }
    var steps: [Step] = []
    var i = 0, j = 0
    while i < a.count || j < b.count {
        if i < a.count, j < b.count, a[i].word == b[j].word {
            steps.append(.same(i, j))
            i += 1
            j += 1
        } else if i < a.count, j == b.count || lcs[i + 1][j] >= lcs[i][j + 1] {
            steps.append(.removed(i))
            i += 1
        } else {
            steps.append(.added(j))
            j += 1
        }
    }
    return steps
}

/// join adds p to parts, joining it with the part before when they are of a
/// kind, and changed words a space apart: "[-we was-]".
private func join(_ parts: inout [DiffPart], _ p: DiffPart) {
    if case let .same(s) = p, s.isEmpty { return }
    if parts.count >= 2, case let .same(gap) = parts[parts.count - 1], gap.allSatisfy(\.isWhitespace) {
        switch (parts[parts.count - 2], p) {
        case let (.removed(x), .removed(y)):
            parts.removeLast(2)
            parts.append(.removed(x + gap + y))
            return
        case let (.added(x), .added(y)):
            parts.removeLast(2)
            parts.append(.added(x + gap + y))
            return
        default: break
        }
    }
    switch (parts.last, p) {
    case let (.same(x)?, .same(y)): parts[parts.count - 1] = .same(x + y)
    case let (.removed(x)?, .removed(y)): parts[parts.count - 1] = .removed(x + y)
    case let (.added(x)?, .added(y)): parts[parts.count - 1] = .added(x + y)
    default: parts.append(p)
    }
}

/// changeCount is how many places a diff changes: a removed word and the
/// added one after it are one change, "teh → the".
public func changeCount(_ parts: [DiffPart]) -> Int {
    var n = 0, inChange = false
    for p in parts {
        switch p {
        case let .same(s) where s.allSatisfy(\.isWhitespace) && inChange:
            continue // the space between a removed and an added word
        case .same:
            inChange = false
        case .removed, .added:
            if !inChange { n += 1 }
            inChange = true
        }
    }
    return n
}

private func text(of p: DiffPart) -> String {
    switch p {
    case let .same(s), let .removed(s), let .added(s): return s
    }
}

private struct Token {
    var word: String
    var space: String
    var text: String { word + space }
}

/// tokens splits s into words, each with the spaces and line breaks after it.
/// Spaces before the first word belong to no word and are dropped.
private func tokens(_ s: String) -> [Token] {
    var out: [Token] = []
    var word = "", space = ""
    for ch in s {
        if ch.isWhitespace {
            if !word.isEmpty { space.append(ch) }
        } else {
            if !space.isEmpty {
                out.append(Token(word: word, space: space))
                word = ""
                space = ""
            }
            word.append(ch)
        }
    }
    if !word.isEmpty { out.append(Token(word: word, space: space)) }
    return out
}

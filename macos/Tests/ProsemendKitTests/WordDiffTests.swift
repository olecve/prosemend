import Testing
@testable import ProsemendKit

/// The diff as the panel shows it: [-removed-] and {+added+}.
private func show(_ parts: [DiffPart]) -> String {
    parts.map {
        switch $0 {
        case let .same(s): return s
        case let .removed(s): return "[-\(s)-]"
        case let .added(s): return "{+\(s)+}"
        }
    }.joined()
}

@Test func typoFix() {
    #expect(show(wordDiff("teh cat", "the cat")) == "[-teh-] {+the+} cat")
}

@Test func addedAndRemovedWords() {
    #expect(show(wordDiff("we was waiting for answer", "We were waiting for an answer.")) ==
        "[-we was-] {+We were+} waiting for [-answer-] {+an answer.+}")
    #expect(show(wordDiff("the cat is ok", "the cat")) == "the cat [-is ok-]")
}

@Test func keepsTheLinesOfTheNewText() {
    #expect(show(wordDiff("one\ntwo", "one\ntwo three")) == "one\ntwo {+three+}")
}

@Test func sameAndEmptyTexts() {
    #expect(wordDiff("same text", "same text") == [.same("same text")])
    #expect(wordDiff("", "") == [])
    #expect(show(wordDiff("", "new")) == "{+new+}")
}

@Test func tooLongToCompareComesBackWhole() {
    #expect(wordDiff("a b c", "a b d", maxCells: 4) == [.added("a b d")])
}

@Test func aReplacedWordIsOneChange() {
    #expect(changeCount(wordDiff("teh cat", "the cat")) == 1)
    #expect(changeCount(wordDiff("we was waiting for answer", "We were waiting for an answer.")) == 2)
    #expect(changeCount(wordDiff("same", "same")) == 0)
    #expect(changeCount(wordDiff("a b c", "x b y")) == 2)
}

@Test func sidesMarkEachTextOnItsOwn() {
    let s = sides("teh cat", "the cat")
    #expect(show(s.old) == "[-teh-] cat")
    #expect(show(s.new) == "{+the+} cat")
    let t = sides("we was waiting\nfor answer", "We were waiting\nfor an answer.")
    #expect(show(t.old) == "[-we was-] waiting\nfor [-answer-]")
    #expect(show(t.new) == "{+We were+} waiting\nfor {+an answer.+}")
    #expect(sides("same", "same").old == [.same("same")])
    #expect(sides("a b", "a c", maxCells: 1).new == [.same("a c")])
}

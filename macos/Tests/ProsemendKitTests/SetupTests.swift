import Foundation
import Testing
@testable import ProsemendKit

@Test func folderPrefersTheSettingThenTheAppsFolder() {
    let app = URL(fileURLWithPath: "/pkg/Prosemend.app")
    let home = URL(fileURLWithPath: "/Users/me")
    let programs: Set<String> = ["/custom/prosemend", "/pkg/prosemend", "/Users/me/Library/Application Support/prosemend/prosemend"]
    let isProgram = { (u: URL) in programs.contains(u.path) }

    #expect(Setup.folder(app: app, setting: "/custom", home: home, isProgram: isProgram)?.path == "/custom")
    #expect(Setup.folder(app: app, setting: nil, home: home, isProgram: isProgram)?.path == "/pkg")
    // A setting without the program falls through.
    #expect(Setup.folder(app: app, setting: "/empty", home: home, isProgram: isProgram)?.path == "/pkg")
    let elsewhere = URL(fileURLWithPath: "/Applications/Prosemend.app")
    #expect(Setup.folder(app: elsewhere, setting: "", home: home, isProgram: isProgram)?.path == "/Users/me/Library/Application Support/prosemend")
    #expect(Setup.folder(app: elsewhere, setting: nil, home: home, isProgram: { _ in false }) == nil)
}

@Test func serverStartsWithTheLastModel() {
    #expect(Setup.arguments(port: 8090) == ["-plain", "-engine", "last", "-port", "8090"])
    #expect(Setup.port(setting: 0) == 8090 && Setup.port(setting: 8126) == 8126 && Setup.port(setting: 70000) == 8090)
}

@Test func whyLinesSplitChangesFromReasons() {
    let text = """
    - "hey" → "Hey": A sentence starts with a capital letter.
    - added ".": A sentence ends with a full stop.
    - added "the": It is "the meeting".

    A note the model added.
    """
    #expect(whyLines(text) == [
        WhyLine(change: "hey → Hey", reason: "A sentence starts with a capital letter."),
        WhyLine(change: #"added ".""#, reason: "A sentence ends with a full stop."),
        WhyLine(change: "added the", reason: #"It is "the meeting"."#),
        WhyLine(change: "", reason: "A note the model added."),
    ])
}

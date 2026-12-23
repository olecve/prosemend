import Foundation

/// Where and how the app runs the prosemend server.
public enum Setup {
    /// The port of prosemend's API, as its -port default. The dashboard in
    /// the terminal uses it too, so the app and the dashboard share a server.
    public static let defaultPort = 8090

    /// The port to use: the app's "port" setting, if it is one.
    public static func port(setting: Int) -> Int { (1 ... 65535).contains(setting) ? setting : defaultPort }

    /// The arguments of the server the app starts: no terminal UI, and the
    /// model that loaded last time, as chosen in the dashboard.
    public static func arguments(port: Int) -> [String] { ["-plain", "-engine", "last", "-port", String(port)] }

    /// The arguments of the server with a model chosen in the app. The
    /// server records it when it loads, so the next launch starts it with
    /// arguments(port:).
    public static func arguments(port: Int, model: String) -> [String] {
        ["-plain", "-engine", "llama", "-model", model, "-port", String(port)]
    }

    /// The folder with the prosemend program, its models and prompt files:
    /// the one set in the app's settings, else the folder the app is in (an
    /// unzipped package, or dist/ in the repo), else
    /// ~/Library/Application Support/prosemend. nil when none has prosemend.
    public static func folder(app: URL, setting: String?, home: URL,
                              isProgram: (URL) -> Bool = { FileManager.default.isExecutableFile(atPath: $0.path) }) -> URL? {
        var candidates: [URL] = []
        if let s = setting, !s.isEmpty {
            candidates.append(URL(fileURLWithPath: (s as NSString).expandingTildeInPath, isDirectory: true))
        }
        candidates.append(app.deletingLastPathComponent())
        candidates.append(home.appendingPathComponent("Library/Application Support/prosemend", isDirectory: true))
        return candidates.first { isProgram($0.appendingPathComponent("prosemend")) }
    }
}

/// A line of a Why answer: a change and the reason for it.
public struct WhyLine: Equatable, Sendable {
    /// The change, like `was → were` or `added "."`; "" for a line in
    /// another form, which is all reason.
    public var change: String
    public var reason: String

    public init(change: String, reason: String) {
        self.change = change
        self.reason = reason
    }
}

/// whyLines splits an explanation, lines of `- "a" → "b": why`, into changes
/// and reasons. Quotes go, but stay around a mark alone: `added "."`. A line
/// in another form, as a model may write, is kept whole.
public func whyLines(_ text: String) -> [WhyLine] {
    text.split(separator: "\n", omittingEmptySubsequences: true).map { raw in
        let line = String(raw)
        guard line.hasPrefix("- "), let colon = line.range(of: ": ") else { return WhyLine(change: "", reason: line) }
        var change = String(line[line.index(line.startIndex, offsetBy: 2) ..< colon.lowerBound])
        guard change.contains(where: { "\"“”".contains($0) }) else { return WhyLine(change: "", reason: line) }
        let plain = change.filter { !"\"“”".contains($0) }
        var word = plain
        for prefix in ["added ", "removed "] where word.hasPrefix(prefix) {
            word.removeFirst(prefix.count)
        }
        if word.contains(where: \.isLetter) { change = plain }
        return WhyLine(change: change, reason: String(line[colon.upperBound...]).trimmingCharacters(in: .whitespaces))
    }
}

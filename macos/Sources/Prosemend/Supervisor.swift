import AppKit
import ProsemendKit

/// Supervisor runs the prosemend server: it starts it with the model that
/// loaded last time, stops it when the app quits, and steps aside for the
/// dashboard in a terminal, which runs its own server on the same port.
@MainActor
final class Supervisor: ObservableObject {
    enum State: Equatable {
        case starting
        /// Our server runs, and its model is loading.
        case loading
        case ready
        /// A server we did not start answers: the dashboard in a terminal.
        case dashboard(ready: Bool)
        /// No folder with the prosemend program was found.
        case noProgram
        case failed(String)
    }

    @Published private(set) var state: State = .starting {
        didSet { if state != oldValue { note(summary) } }
    }
    /// The log: the server's own lines, which never have texts, and the
    /// app's, like starting the server. The last 300.
    @Published private(set) var log: [String] = []
    @Published var logOpen = true
    /// The "port" and "folder" settings: defaults write io.github.olecve.prosemend port 8091
    let port = Setup.port(setting: UserDefaults.standard.integer(forKey: "port"))
    lazy var client = Client(port: port)
    private(set) var folder: URL?
    private var process: Process?
    private var stopping = false
    /// The last lines the server printed: its log, which never has texts.
    private var tail: [String] = []
    /// No server starts before this, so the dashboard can take the port.
    private var pauseUntil = Date.distantPast
    private var timer: Timer?

    var summary: String {
        switch state {
        case .starting: return "Starting prosemend…"
        case .loading: return "Loading the model…"
        case .ready: return "Ready"
        case .dashboard(true): return "Ready, through the dashboard in Terminal"
        case .dashboard(false): return "The dashboard in Terminal has no model running"
        case .noProgram: return "prosemend not found: put Prosemend.app next to the prosemend program"
        case let .failed(why): return why
        }
    }

    var isReady: Bool { state == .ready || state == .dashboard(ready: true) }

    func start() {
        folder = Setup.folder(app: Bundle.main.bundleURL, setting: UserDefaults.standard.string(forKey: "folder"),
                              home: FileManager.default.homeDirectoryForCurrentUser)
        timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in await self?.check() }
        }
        Task { await check() }
    }

    /// check looks at the server every two seconds, and starts ours when
    /// none answers.
    func check() async {
        let health = await client.health()
        if let p = process, p.isRunning {
            state = health == .ready ? .ready : .loading
            return
        }
        switch health {
        case .ready: state = .dashboard(ready: true)
        case .notReady: state = .dashboard(ready: false)
        case .down:
            if Date() < pauseUntil { return }
            if case .failed = state { return } // until Restart
            launch()
        }
    }

    func restart() {
        stop()
        state = .starting
        pauseUntil = .distantPast
        launch()
    }

    private func launch() {
        guard let folder else {
            state = .noProgram
            return
        }
        let p = Process()
        p.executableURL = folder.appendingPathComponent("prosemend")
        p.arguments = Setup.arguments(port: port)
        p.currentDirectoryURL = folder
        let out = Pipe()
        p.standardOutput = out
        p.standardError = out
        out.fileHandleForReading.readabilityHandler = { [weak self] h in
            let lines = String(decoding: h.availableData, as: UTF8.self).split(separator: "\n").map(String.init)
            Task { @MainActor in self?.keep(lines) }
        }
        p.terminationHandler = { [weak self] proc in
            let code = proc.terminationStatus
            Task { @MainActor in self?.ended(code) }
        }
        stopping = false
        tail = []
        note("starting prosemend -plain -engine last in \(folder.path)")
        do {
            try p.run()
            process = p
            state = .starting
        } catch {
            state = .failed("Cannot run prosemend: \(error.localizedDescription)")
        }
    }

    private func keep(_ lines: [String]) {
        tail = Array((tail + lines).suffix(20))
        log = Array((log + lines).suffix(300))
    }

    /// note adds a line of the app's own to the log, with the time, as the
    /// server's lines have.
    func note(_ text: String) {
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss"
        log = Array((log + [f.string(from: Date()) + " " + text]).suffix(300))
    }

    private func ended(_ code: Int32) {
        process = nil
        if stopping { return }
        // "prosemend: -engine last: no model has loaded yet …" says what to do.
        let last = tail.last { $0.hasPrefix("prosemend:") } ?? tail.last ?? "exit code \(code)"
        state = .failed("prosemend stopped: " + last.replacingOccurrences(of: "prosemend: ", with: ""))
    }

    /// stop ends our server, if it runs, and waits for it, so llama-server
    /// ends too.
    func stop() {
        guard let p = process, p.isRunning else { return }
        stopping = true
        p.interrupt()
        let deadline = Date().addingTimeInterval(5)
        while p.isRunning, Date() < deadline {
            RunLoop.current.run(until: Date().addingTimeInterval(0.05))
        }
        if p.isRunning { p.terminate() }
        process = nil
    }

    /// openDashboard stops our server and opens the dashboard in Terminal,
    /// which starts its own. When it quits, the app starts the server again
    /// with the model chosen there.
    func openDashboard() {
        guard let folder else { return }
        stop()
        pauseUntil = Date().addingTimeInterval(15)
        let quoted = "'" + folder.path.replacingOccurrences(of: "'", with: "'\\''") + "'"
        let script = FileManager.default.temporaryDirectory.appendingPathComponent("prosemend-dashboard.command")
        do {
            try "#!/bin/sh\ncd \(quoted) && exec ./prosemend\n".write(to: script, atomically: true, encoding: .utf8)
            try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: script.path)
            NSWorkspace.shared.open(script)
        } catch {
            state = .failed("Cannot open the dashboard: \(error.localizedDescription)")
        }
    }
}

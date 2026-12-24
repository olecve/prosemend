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
        /// No model has loaded yet: the picker shows in the window.
        case needsModel
        /// A model downloads, to start when it is done.
        case downloading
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
    /// The running model's file name, from the server's health, or "fake".
    @Published private(set) var engine: String?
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
    /// The models to choose from, and a download (ADR 0019).
    let choice = ModelChoice()
    private var downloader: Process?
    private var downloadErrors: [String] = []
    private var downloadedPath: String?

    var summary: String {
        switch state {
        case .starting: return "Starting prosemend…"
        case .loading: return "Loading the model…"
        case .ready: return "Ready"
        case .dashboard(true): return "Ready, through the dashboard in Terminal"
        case .dashboard(false): return "The dashboard in Terminal has no model running"
        case .needsModel: return "Choose a model to start"
        case .downloading: return "Downloading the model…"
        case .noProgram: return "prosemend not found: put Prosemend.app next to the prosemend program"
        case let .failed(why): return why
        }
    }

    var isReady: Bool { state == .ready || state == .dashboard(ready: true) }

    func start() {
        folder = Setup.folder(app: Bundle.main.bundleURL, setting: UserDefaults.standard.string(forKey: "folder"),
                              home: FileManager.default.homeDirectoryForCurrentUser)
        // For the models' names, before the picker is ever open.
        if folder != nil, let list = models(quiet: true) { choice.list = list }
        timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in await self?.check() }
        }
        Task { await check() }
    }

    /// check looks at the server every two seconds, and starts ours when
    /// none answers.
    func check() async {
        let (health, engine) = await client.status()
        if self.engine != engine { self.engine = engine }
        if let p = process, p.isRunning {
            state = health == .ready ? .ready : .loading
            return
        }
        switch health {
        case .ready, .notReady:
            state = .dashboard(ready: health == .ready)
            // The dashboard runs a model now: nothing to choose here.
            if choice.open, choice.download == nil { choice.open = false }
        case .down:
            if Date() < pauseUntil { return }
            switch state {
            case .failed, .needsModel, .downloading: return // until Restart or a choice
            default: launch()
            }
        }
    }

    func restart() {
        stopDownloadAndWait()
        stop()
        state = .starting
        pauseUntil = .distantPast
        launch()
    }

    /// launch starts our server with model, or with the one that loaded last
    /// time. With none, it shows the picker instead.
    private func launch(model: String? = nil) {
        guard let folder else {
            state = .noProgram
            return
        }
        if model == nil {
            guard let list = models() else { return }
            if list.last == nil {
                choice.show(list)
                choice.canCancel = false
                choice.open = true
                state = .needsModel
                return
            }
        }
        choice.open = false
        let p = Process()
        p.executableURL = folder.appendingPathComponent("prosemend")
        p.arguments = model.map { Setup.arguments(port: port, model: $0) } ?? Setup.arguments(port: port)
        p.currentDirectoryURL = folder
        let out = Pipe()
        p.standardOutput = out
        p.standardError = out
        out.fileHandleForReading.readabilityHandler = { [weak self] h in
            let data = h.availableData
            if data.isEmpty { h.readabilityHandler = nil } // the end
            let lines = String(decoding: data, as: UTF8.self).split(separator: "\n").map(String.init)
            Task { @MainActor in self?.keep(lines) }
        }
        p.terminationHandler = { [weak self] proc in
            let code = proc.terminationStatus
            Task { @MainActor in self?.ended(proc, code) }
        }
        stopping = false
        tail = []
        chosen = model
        note("starting prosemend \((p.arguments ?? []).joined(separator: " ")) in \(folder.path)")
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
        // A model chosen here that does not load leaves the server up with
        // no engine, as "loading" for ever: stop it and choose again. The
        // server logs "<file> did not load: <why>" (cmd/prosemend/bridge.go).
        if let model = chosen, let line = lines.first(where: { $0.contains(" did not load: ") }) {
            let file = (model as NSString).lastPathComponent
            stop()
            state = .needsModel
            changeModel()
            choice.canCancel = false
            choice.error = "\(choice.list?.name(engine: file) ?? file) did not load: "
                + (line.components(separatedBy: " did not load: ").last ?? "")
        }
    }

    /// The model chosen in the picker for the running server; nil when it
    /// runs the one that loaded last.
    private var chosen: String?

    /// note adds a line of the app's own to the log, with the time, as the
    /// server's lines have.
    func note(_ text: String) {
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss"
        log = Array((log + [f.string(from: Date()) + " " + text]).suffix(300))
    }

    private func ended(_ proc: Process, _ code: Int32) {
        // A server stopped for a new one may end after the new one started.
        guard proc === process else { return }
        process = nil
        if stopping { return }
        // "prosemend: -engine last: no model has loaded yet …" says what to do.
        let last = tail.last { $0.hasPrefix("prosemend:") } ?? tail.last ?? "exit code \(code)"
        state = .failed("prosemend stopped: " + last.replacingOccurrences(of: "prosemend: ", with: ""))
    }

    /// models runs `prosemend models` in the folder the server runs in, so
    /// both see the same models folder. It takes a few milliseconds.
    private func models(quiet: Bool = false) -> ModelList? {
        guard let folder else { return nil }
        let p = Process()
        p.executableURL = folder.appendingPathComponent("prosemend")
        p.arguments = ["models"]
        p.currentDirectoryURL = folder
        let out = Pipe()
        p.standardOutput = out
        p.standardError = FileHandle.nullDevice
        do {
            try p.run()
            let data = out.fileHandleForReading.readDataToEndOfFile()
            p.waitUntilExit()
            return try ModelList.parse(data)
        } catch {
            if !quiet { state = .failed("Cannot list the models: \(error.localizedDescription)") }
            return nil
        }
    }

    /// modelName is the running model as people know it: its catalog name.
    var modelName: String? {
        guard let engine else { return nil }
        return choice.list?.name(engine: engine) ?? (modelFile(engine: engine) as NSString).deletingPathExtension
    }

    /// Our server runs, or none does: the dashboard's model is changed there.
    var canChangeModel: Bool {
        if case .dashboard = state { return false }
        return choice.download == nil
    }

    /// changeModel opens the picker, to start another model.
    func changeModel() {
        guard let list = models() else { return }
        choice.error = nil
        choice.show(list)
        choice.canCancel = process?.isRunning == true
        choice.open = true
    }

    func closePicker() {
        choice.open = false
    }

    /// use starts m, after downloading it if it is not in the folder yet.
    func use(_ m: ModelEntry) {
        if case .dashboard = state {
            choice.open = false
            return
        }
        choice.error = nil
        if let path = m.path {
            stop()
            pauseUntil = .distantPast
            launch(model: path)
        } else {
            download(m)
        }
    }

    private func download(_ m: ModelEntry) {
        guard let folder, downloader == nil else { return }
        let p = Process()
        p.executableURL = folder.appendingPathComponent("prosemend")
        p.arguments = ["download", m.file]
        p.currentDirectoryURL = folder
        let out = Pipe(), err = Pipe()
        p.standardOutput = out
        p.standardError = err
        out.fileHandleForReading.readabilityHandler = { [weak self] h in
            let chunk = h.availableData
            if chunk.isEmpty { h.readabilityHandler = nil }
            Task { @MainActor in self?.downloadOutput(chunk) }
        }
        err.fileHandleForReading.readabilityHandler = { [weak self] h in
            let data = h.availableData
            if data.isEmpty { h.readabilityHandler = nil }
            let lines = String(decoding: data, as: UTF8.self).split(separator: "\n").map(String.init)
            Task { @MainActor in self?.downloadErrors += lines }
        }
        p.terminationHandler = { [weak self] proc in
            let code = proc.terminationStatus
            // Let the last lines of output arrive first.
            Task { @MainActor in
                try? await Task.sleep(for: .milliseconds(200))
                self?.downloadEnded(code)
            }
        }
        downloadErrors = []
        downloadBuffer = ""
        downloadedPath = nil
        choice.download = .init(file: m.file, total: m.size)
        note("downloading \(m.file)")
        do {
            try p.run()
            downloader = p
            if process?.isRunning != true { state = .downloading }
        } catch {
            choice.download = nil
            choice.error = "Cannot run prosemend download: \(error.localizedDescription)"
        }
    }

    /// Output of the download that is not a whole line yet.
    private var downloadBuffer = ""

    private func downloadOutput(_ chunk: Data) {
        downloadBuffer += String(decoding: chunk, as: UTF8.self)
        while let nl = downloadBuffer.firstIndex(of: "\n") {
            let text = String(downloadBuffer[..<nl])
            downloadBuffer = String(downloadBuffer[downloadBuffer.index(after: nl)...])
            guard let line = DownloadLine.parse(text), var d = choice.download else { continue }
            if let done = line.done { d.done = done }
            if let total = line.total, total > 0 { d.total = total }
            if let s = line.status { d.status = s.isEmpty ? nil : s }
            if let path = line.path { downloadedPath = path }
            choice.download = d
        }
    }

    private func downloadEnded(_ code: Int32) {
        downloader = nil
        let file = choice.download?.file ?? "the model"
        choice.download = nil
        if code == 0, let path = downloadedPath {
            note("downloaded \(file)")
            if case .dashboard = state {
                choice.open = false
                return // the dashboard has the port; the model is in the folder for later
            }
            stop()
            pauseUntil = .distantPast
            launch(model: path)
            return
        }
        if code == 130 {
            note("stopped the download of \(file)")
        } else {
            let why = downloadErrors.last?.replacingOccurrences(of: "prosemend: ", with: "") ?? "exit code \(code)"
            note("download failed: \(why)")
            choice.error = why.prefix(1).uppercased() + why.dropFirst()
        }
        if let list = models() { choice.show(list) }
        if state == .downloading { state = .needsModel }
    }

    func stopDownload() {
        downloader?.interrupt()
    }

    /// stopDownloadAndWait stops a download as the app quits, and waits a
    /// little, so it saves where it stopped and resumes next time.
    func stopDownloadAndWait() {
        guard let p = downloader, p.isRunning else { return }
        p.interrupt()
        let deadline = Date().addingTimeInterval(3)
        while p.isRunning, Date() < deadline {
            RunLoop.current.run(until: Date().addingTimeInterval(0.05))
        }
        if p.isRunning { p.terminate() }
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

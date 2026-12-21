import AppKit
import ProsemendKit
import SwiftUI

/// The modes the panel offers, with the keys the dashboard uses for them.
enum Mode: String, CaseIterable, Identifiable {
    case fix, polish, shorten, friendly, formal

    var id: String { rawValue }
    var title: String {
        switch self {
        case .fix: return "Fix"
        case .polish: return "Polish"
        case .shorten: return "Shorter"
        case .friendly: return "Friendlier"
        case .formal: return "More formal"
        }
    }

    var key: String {
        switch self {
        case .fix: return "f"
        case .polish: return "p"
        case .shorten: return "s"
        case .friendly: return "g"
        case .formal: return "t"
        }
    }

    /// The name of the result, as in the dashboard.
    var resultLabel: String {
        switch self {
        case .fix: return "Fixed"
        case .polish: return "Polished"
        default: return "Result"
        }
    }

    var working: String {
        switch self {
        case .fix: return "Fixing…"
        case .polish: return "Polishing…"
        case .shorten: return "Making it shorter…"
        case .friendly: return "Making it friendlier…"
        case .formal: return "Making it more formal…"
        }
    }
}

/// PanelModel is the selected text and what prosemend made of it, in each
/// mode tried. It lives in memory only, until the next selection.
@MainActor
final class PanelModel: ObservableObject {
    @Published var original = ""
    @Published var mode: Mode = .fix
    @Published var results: [Mode: Correction] = [:]
    @Published var running: Set<Mode> = []
    @Published var errors: [Mode: String] = [:]
    @Published var why: [WhyLine]?
    @Published var whyRunning = false
    @Published var note: String?
    /// A message in place of a result, like "Select some text first".
    @Published var message: String?
    @Published var askAccess = false
    /// The window's text box. Not a SwiftUI @State: that is a macro, and its
    /// plugin comes only with Xcode, not with the Command Line Tools.
    @Published var draft = ""

    let client: Client
    /// Where each request goes, shared by the panel and the window.
    let history: HistoryStore
    init(client: Client, history: HistoryStore) {
        self.client = client
        self.history = history
    }

    var current: Correction? { results[mode] }

    func reset(_ text: String) {
        original = text
        mode = .fix
        results = [:]
        running = []
        errors = [:]
        why = nil
        whyRunning = false
        note = nil
        message = nil
        askAccess = false
    }

    /// run shows mode, asking prosemend only the first time: a model answers
    /// a text the same way every time.
    func run(_ m: Mode) {
        mode = m
        why = nil
        note = nil
        guard results[m] == nil, !running.contains(m), !original.isEmpty else { return }
        running.insert(m)
        errors[m] = nil
        let text = original
        Task {
            do {
                let r = try await client.correct(mode: m.rawValue, text: text)
                history.add(mode: m.rawValue, original: text, result: r)
                if original == text { results[m] = r }
            } catch {
                history.add(mode: m.rawValue, original: text, result: nil, error: error.localizedDescription)
                if original == text { errors[m] = error.localizedDescription }
            }
            // A new text cleared it already, and may be running m itself.
            if original == text { running.remove(m) }
        }
    }

    /// load shows a request from History again, with its text in the box.
    func load(_ e: HistoryEntry) {
        reset(e.original)
        draft = e.original
        mode = Mode(rawValue: e.mode) ?? .fix
        if let r = e.result {
            results[mode] = r
        } else {
            errors[mode] = e.error
        }
    }

    func explain() {
        guard let r = current, r.text != original, !r.rejected, why == nil, !whyRunning else {
            if current?.rejected == true || current?.text == original { note = "No changes to explain" }
            return
        }
        whyRunning = true
        let m = mode
        Task {
            do {
                let text = try await client.explain(text: original, corrected: r.text)
                if mode == m { why = whyLines(text) }
            } catch {
                if mode == m { note = "Why failed: \(error.localizedDescription)" }
            }
            whyRunning = false
        }
    }
}

/// The panel's look: the result as a diff, the modes, and the keys.
struct PanelView: View {
    @ObservedObject var model: PanelModel
    @ObservedObject var server: Supervisor

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            header
            if let message = model.message {
                Text(message).fixedSize(horizontal: false, vertical: true)
                if model.askAccess {
                    Button("Open Privacy & Security Settings") { Selection.openSettings() }
                }
            } else {
                modes
                ResultView(model: model, scrollHeight: 260)
            }
            Divider()
            footer
        }
        .padding(16)
        .frame(width: 540)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(.separator))
    }

    private var header: some View {
        HStack(spacing: 6) {
            Text("prosemend").font(.headline).foregroundStyle(.blue)
            Spacer()
            Circle().fill(server.isReady ? Color.green : Color.orange).frame(width: 7, height: 7)
            Text(server.summary).font(.caption).foregroundStyle(.secondary).lineLimit(1)
        }
    }

    private var modes: some View {
        HStack(spacing: 6) {
            ForEach(Mode.allCases) { m in
                Button { model.run(m) } label: {
                    HStack(spacing: 4) {
                        Text(m.key).font(.caption.monospaced()).foregroundStyle(.secondary)
                        Text(m.title)
                    }
                    .padding(.horizontal, 8).padding(.vertical, 4)
                    .background(model.mode == m ? Color.accentColor.opacity(0.25) : Color.secondary.opacity(0.1),
                                in: RoundedRectangle(cornerRadius: 6))
                }
                .buttonStyle(.plain)
            }
        }
    }

    private var footer: some View {
        HStack(spacing: 14) {
            key("⏎", "Replace")
            key("⌘C", "Copy")
            key("W", "Why")
            key("esc", "Cancel")
            Spacer()
            if let note = model.note {
                Text(note).font(.callout.bold()).foregroundStyle(.green)
            }
        }
    }

    private func key(_ k: String, _ label: String) -> some View {
        HStack(spacing: 4) {
            Text(k).font(.caption.monospaced().bold())
                .padding(.horizontal, 5).padding(.vertical, 1)
                .background(Color.secondary.opacity(0.18), in: RoundedRectangle(cornerRadius: 4))
            Text(label).font(.caption)
        }
    }

}

/// Panel floats over every app without taking the focus from it, so the
/// selection stays and Paste goes back to it, yet it gets the keys.
final class Panel: NSPanel {
    var onKey: ((NSEvent) -> Bool)?

    init() {
        super.init(contentRect: NSRect(x: 0, y: 0, width: 540, height: 200),
                   styleMask: [.nonactivatingPanel, .borderless], backing: .buffered, defer: true)
        level = .floating
        isOpaque = false
        backgroundColor = .clear
        hasShadow = true
        hidesOnDeactivate = false
        collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
    }

    override var canBecomeKey: Bool { true }

    override func keyDown(with event: NSEvent) {
        if onKey?(event) != true { super.keyDown(with: event) }
    }

    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        if event.modifierFlags.contains(.command), onKey?(event) == true { return true }
        return super.performKeyEquivalent(with: event)
    }

    override func cancelOperation(_ sender: Any?) {
        if let e = NSApp.currentEvent { _ = onKey?(e) }
    }
}

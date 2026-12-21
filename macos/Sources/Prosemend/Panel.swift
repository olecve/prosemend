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

    let client: Client
    init(client: Client) { self.client = client }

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
        Task {
            do {
                results[m] = try await client.correct(mode: m.rawValue, text: original)
            } catch {
                errors[m] = error.localizedDescription
            }
            running.remove(m)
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
                result
                if let why = model.why { whyList(why) }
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

    @ViewBuilder private var result: some View {
        if model.running.contains(model.mode) {
            HStack(spacing: 8) {
                ProgressView().controlSize(.small)
                Text(model.mode.working).foregroundStyle(.secondary)
            }
        } else if let err = model.errors[model.mode] {
            Label(err, systemImage: "xmark.octagon").foregroundStyle(.red)
        } else if let r = model.current {
            // A long result scrolls; a short one, most of them, is just text.
            if r.text.count + model.original.count > 900 || r.text.filter({ $0 == "\n" }).count > 8 {
                ScrollView { diffView(r) }.frame(height: 260)
            } else {
                diffView(r)
            }
            if r.rejected {
                Label("Kept your text: the answer \(r.reason), which fix does not allow.", systemImage: "exclamationmark.triangle")
                    .foregroundStyle(.orange)
            } else if !r.warning.isEmpty {
                Label("Check the result: \(r.warning)", systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
            }
            Text(r.text == model.original ? "No changes" : "\(changes(r)) · \(seconds(r.ms))")
                .font(.caption).foregroundStyle(.secondary)
        }
        if model.whyRunning {
            HStack(spacing: 8) {
                ProgressView().controlSize(.small)
                Text("The model is explaining the changes…").foregroundStyle(.secondary)
            }
        }
    }

    private func diffView(_ r: Correction) -> some View {
        Text(diffText(r))
            .font(.body)
            .lineSpacing(2)
            .textSelection(.enabled)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func whyList(_ lines: [WhyLine]) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text("Why").font(.subheadline.bold())
                Text("the model can be wrong").font(.caption).italic().foregroundStyle(.secondary)
            }
            Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: 12, verticalSpacing: 4) {
                ForEach(Array(lines.enumerated()), id: \.offset) { _, line in
                    GridRow {
                        Text(line.change).bold()
                        Text(line.reason)
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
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

    /// The result with removed words struck through in red and added ones
    /// in green, underlined for those who cannot tell red from green.
    private func diffText(_ r: Correction) -> AttributedString {
        var out = AttributedString()
        for part in wordDiff(model.original, r.text) {
            switch part {
            case let .same(s):
                out += AttributedString(s)
            case let .removed(s):
                var a = AttributedString(s)
                a.foregroundColor = .red
                a.strikethroughStyle = .single
                out += a
            case let .added(s):
                var a = AttributedString(s)
                a.foregroundColor = .green
                a.underlineStyle = .single
                out += a
            }
        }
        return out
    }

    private func changes(_ r: Correction) -> String {
        let n = changeCount(wordDiff(model.original, r.text))
        return n == 1 ? "1 change" : "\(n) changes"
    }

    private func seconds(_ ms: Int) -> String {
        ms < 1000 ? "\(ms) ms" : String(format: "%.1f s", Double(ms) / 1000)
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

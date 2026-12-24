import AppKit
import ProsemendKit
import SwiftUI

/// WriteView is the window to paste or write a text in, and see what
/// prosemend makes of it: the text, the modes, and the result below.
struct WriteView: View {
    @ObservedObject var model: PanelModel
    @ObservedObject var server: Supervisor
    @ObservedObject var choice: ModelChoice
    @FocusState private var editing: Bool

    private var blank: Bool { model.draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var body: some View {
        HSplitView {
            HistoryView(history: model.history, model: model)
                .frame(minWidth: 200, idealWidth: 250, maxWidth: 380)
            VStack(spacing: 0) {
                if choice.open {
                    ScrollView {
                        ModelPicker(choice: choice, use: server.use, stop: server.stopDownload, cancel: server.closePicker)
                            .frame(maxWidth: 680)
                            .frame(maxWidth: .infinity)
                    }
                    .frame(maxHeight: .infinity)
                } else {
                    main
                }
                LogView(server: server)
            }
            .frame(minWidth: 540)
        }
        .frame(minWidth: 760, minHeight: 560)
        .onAppear { editing = true }
    }

    private var main: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 6) {
                Text("Your text").font(.headline)
                Spacer()
                Circle().fill(server.isReady ? Color.green : Color.orange).frame(width: 7, height: 7)
                Text(server.summary).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                if let name = server.modelName {
                    Text("· \(name)").font(.caption.bold()).foregroundStyle(.secondary).lineLimit(1)
                }
                Button("Change…") { server.changeModel() }
                    .controlSize(.small)
                    .disabled(!server.canChangeModel)
                    .help(server.canChangeModel ? "Choose another model"
                          : server.choice.download != nil ? "A model is downloading"
                          : "The dashboard in Terminal runs the model: change it there, or quit the dashboard")
            }
            editor
            modes
            Divider()
            HStack {
                Text("Result").font(.headline)
                if !model.original.isEmpty, model.original != model.draft {
                    Text("for an earlier text: ⌘↩ runs it again").font(.caption).foregroundStyle(.orange)
                }
                Spacer()
            }
            ScrollView {
                if model.original.isEmpty {
                    Text("The result shows here, with removed words struck through and added ones underlined.")
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity, alignment: .leading)
                } else {
                    ResultView(model: model, scrollHeight: nil)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
            .frame(minHeight: 120)
            actions
        }
        .padding(16)
    }

    private var editor: some View {
        ZStack(alignment: .topLeading) {
            TextEditor(text: $model.draft)
                .font(.body)
                .focused($editing)
                .scrollContentBackground(.hidden)
                .padding(6)
            if model.draft.isEmpty {
                Text("Paste or write a text, then press ⌘↩")
                    .foregroundStyle(.tertiary)
                    .padding(.horizontal, 11).padding(.vertical, 6)
                    .allowsHitTesting(false)
            }
        }
        .background(Color(nsColor: .textBackgroundColor), in: RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(.separator))
        .frame(minHeight: 120, idealHeight: 200)
    }

    private var modes: some View {
        HStack(spacing: 6) {
            ForEach(Array(Mode.allCases.enumerated()), id: \.element) { i, m in
                Button { run(m) } label: {
                    Text(m.title)
                        .padding(.horizontal, 10).padding(.vertical, 5)
                        .background(model.mode == m ? Color.accentColor.opacity(0.25) : Color.secondary.opacity(0.1),
                                    in: RoundedRectangle(cornerRadius: 6))
                }
                .buttonStyle(.plain)
                .keyboardShortcut(KeyEquivalent(Character(String(i + 1))), modifiers: .command)
                .help("\(m.title) (⌘\(i + 1))")
            }
            Spacer()
            Button { run(model.mode) } label: {
                Text("\(model.mode.title)  ⌘↩").padding(.horizontal, 4)
            }
            .buttonStyle(.borderedProminent)
            .keyboardShortcut(.return, modifiers: .command)
            .disabled(blank)
        }
    }

    private var actions: some View {
        HStack(spacing: 10) {
            Button("Copy Result") { copy() }
                .keyboardShortcut("c", modifiers: [.command, .shift])
                .disabled(model.current == nil)
            Button("Why") { model.explain() }
                .keyboardShortcut("i", modifiers: .command)
                .disabled(model.current == nil)
            Button("Edit the Result") {
                if let r = model.current { model.draft = r.text }
                editing = true
            }
            .keyboardShortcut("e", modifiers: .command)
            .disabled(model.current == nil)
            Spacer()
            if let note = model.note {
                Text(note).font(.callout.bold()).foregroundStyle(.green)
            }
        }
        .font(.callout)
    }

    /// run asks for mode on the text in the box; a changed text starts over.
    private func run(_ m: Mode) {
        guard !blank else { return }
        if model.original != model.draft { model.reset(model.draft) }
        model.run(m)
    }

    private func copy() {
        guard let r = model.current else { return }
        Selection.write(r.text, keep: true)
        model.note = "✓ Copied to clipboard"
    }
}

/// WriteWindow is the app's window. While it is open the app has a Dock
/// icon and is in ⌘Tab, as any app with a window; closed, it is back to the
/// menu bar only.
@MainActor
final class WriteWindow: NSObject, NSWindowDelegate {
    let window: NSWindow

    init(model: PanelModel, server: Supervisor) {
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 980, height: 700),
                          styleMask: [.titled, .closable, .miniaturizable, .resizable], backing: .buffered, defer: true)
        super.init()
        window.title = "prosemend"
        window.contentViewController = NSHostingController(rootView: WriteView(model: model, server: server, choice: server.choice))
        window.isReleasedWhenClosed = false
        // Texts stay in memory: no window state is saved with them.
        window.isRestorable = false
        window.delegate = self
        window.center()
        window.setFrameAutosaveName("main")
    }

    func show() {
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
    }

    func windowWillClose(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)
    }
}

/// HistoryView lists the requests of this run, newest first; choosing one
/// shows its text and result again.
struct HistoryView: View {
    @ObservedObject var history: HistoryStore
    let model: PanelModel

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("History").font(.headline)
                Spacer()
                Button("Clear") { history.clear() }
                    .buttonStyle(.borderless)
                    .disabled(history.entries.isEmpty)
            }
            .padding(.horizontal, 12).padding(.vertical, 10)
            if history.entries.isEmpty {
                Text("Requests from this window and from \(HotKey.fixKey.label) show here until you quit. They are not saved.")
                    .font(.caption).foregroundStyle(.secondary)
                    .padding(.horizontal, 12)
                Spacer()
            } else {
                List(history.entries, selection: $history.selected) { e in
                    row(e).tag(e.id)
                }
                .listStyle(.sidebar)
            }
        }
        .onChange(of: history.selected) { _, id in
            if let id, let e = history.entries.first(where: { $0.id == id }) { model.load(e) }
        }
    }

    private func row(_ e: HistoryEntry) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 6) {
                Text("r\(e.id)").monospacedDigit().foregroundStyle(.secondary)
                Text(Mode(rawValue: e.mode)?.title ?? e.mode).bold()
                Spacer()
                Text(e.date, format: .dateTime.hour().minute().second()).font(.caption).foregroundStyle(.secondary)
            }
            Text(e.snippet).font(.callout).lineLimit(2).foregroundStyle(.secondary)
            Text(e.outcome).font(.caption)
                .foregroundStyle(e.outcome == "error" ? Color.red : e.outcome == "kept" ? Color.orange : Color.secondary)
        }
        .padding(.vertical, 3)
    }
}

/// LogView is the log at the bottom of the window: the server's lines and
/// the app's. It can be folded away.
struct LogView: View {
    @ObservedObject var server: Supervisor

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Divider()
            Button { server.logOpen.toggle() } label: {
                Label("Log", systemImage: server.logOpen ? "chevron.down" : "chevron.right").font(.callout.bold())
            }
            .buttonStyle(.borderless)
            .padding(.horizontal, 12).padding(.vertical, 6)
            if server.logOpen {
                ScrollViewReader { proxy in
                    ScrollView {
                        VStack(alignment: .leading, spacing: 1) {
                            ForEach(Array(server.log.enumerated()), id: \.offset) { i, line in
                                Text(line)
                                    .font(.caption.monospaced())
                                    .foregroundStyle(line.contains("failed") || line.contains("stopped:") ? Color.red : Color.secondary)
                                    .textSelection(.enabled)
                                    .id(i)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal, 12).padding(.bottom, 6)
                    }
                    .frame(height: 110)
                    .onChange(of: server.log.count) { _, n in proxy.scrollTo(n - 1, anchor: .bottom) }
                    .onAppear { proxy.scrollTo(server.log.count - 1, anchor: .bottom) }
                }
            }
        }
    }
}

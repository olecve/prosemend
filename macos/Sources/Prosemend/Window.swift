import AppKit
import ProsemendKit
import SwiftUI

/// WriteView is the window to paste or write a text in, and see what
/// prosemend makes of it: the text, the modes, and the result below.
struct WriteView: View {
    @ObservedObject var model: PanelModel
    @ObservedObject var server: Supervisor
    @FocusState private var editing: Bool

    private var blank: Bool { model.draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 6) {
                Text("Your text").font(.headline)
                Spacer()
                Circle().fill(server.isReady ? Color.green : Color.orange).frame(width: 7, height: 7)
                Text(server.summary).font(.caption).foregroundStyle(.secondary).lineLimit(1)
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
        .frame(minWidth: 560, minHeight: 520)
        .onAppear { editing = true }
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
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 680, height: 640),
                          styleMask: [.titled, .closable, .miniaturizable, .resizable], backing: .buffered, defer: true)
        super.init()
        window.title = "prosemend"
        window.contentViewController = NSHostingController(rootView: WriteView(model: model, server: server))
        window.isReleasedWhenClosed = false
        // Texts stay in memory: no window state is saved with them.
        window.isRestorable = false
        window.delegate = self
        window.center()
        window.setFrameAutosaveName("write")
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

import AppKit
import ProsemendKit
import SwiftUI

/// The app: a menu bar item, the server it runs, a window to paste a text
/// in, and the panel the hot key opens. It has a Dock icon only while the
/// window is open (LSUIElement).
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate, NSWindowDelegate {
    let server = Supervisor()
    /// The requests of this run, from the panel and the window.
    let history = HistoryStore()
    lazy var model = PanelModel(client: server.client, history: history)
    let panel = Panel()
    /// The window has its own text, apart from the panel's.
    lazy var writer = WriteWindow(model: PanelModel(client: server.client, history: history), server: server)
    var item: NSStatusItem!
    var hotKey: HotKey?
    /// Where the panel's top left corner goes, as it grows with its content.
    var topLeft = NSPoint.zero

    func applicationDidFinishLaunching(_ notification: Notification) {
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        item.button?.image = NSImage(systemSymbolName: "text.badge.checkmark", accessibilityDescription: "prosemend")
        let menu = NSMenu()
        menu.delegate = self
        item.menu = menu

        let host = NSHostingController(rootView: PanelView(model: model, server: server))
        host.sizingOptions = .preferredContentSize
        panel.contentViewController = host
        panel.delegate = self
        panel.onKey = { [weak self] e in self?.key(e) ?? false }

        let k = HotKey.fixKey
        hotKey = HotKey(code: k.code, modifiers: k.modifiers) { [weak self] in
            Task { @MainActor in await self?.fixSelection() }
        }
        NSApp.mainMenu = mainMenu()
        server.start()
        writer.show()
    }

    /// A click on the Dock icon, or opening the app again, shows the window.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        writer.show()
        return false
    }

    /// mainMenu is the app's menu while the window is open, and gives the
    /// text box its usual keys: ⌘Z, ⌘X, ⌘C, ⌘V, ⌘A.
    private func mainMenu() -> NSMenu {
        let main = NSMenu()
        func submenu(_ title: String, _ items: [NSMenuItem]) {
            let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
            let menu = NSMenu(title: title)
            items.forEach(menu.addItem)
            item.submenu = menu
            main.addItem(item)
        }
        func item(_ title: String, _ action: String, _ key: String, _ mods: NSEvent.ModifierFlags = .command) -> NSMenuItem {
            let i = NSMenuItem(title: title, action: Selector(action), keyEquivalent: key)
            i.keyEquivalentModifierMask = mods
            return i
        }
        func plain(_ i: NSMenuItem) -> NSMenuItem {
            i.target = self
            return i
        }
        submenu("prosemend", [item("Close Window", "performClose:", "w"), item("Quit prosemend", "terminate:", "q")])
        submenu("Edit", [
            item("Undo", "undo:", "z"), item("Redo", "redo:", "z", [.command, .shift]), .separator(),
            plain(item("Cut", "cutPlain:", "x")), plain(item("Copy", "copyPlain:", "c")), item("Paste", "paste:", "v"),
            item("Select All", "selectAll:", "a"),
        ])
        return main
    }

    /// Copy and Cut leave plain text on the clipboard: a result copied from
    /// the window would otherwise keep its diff colors, strikethrough and
    /// underline.
    @objc func copyPlain(_ sender: Any?) { plainText(after: #selector(NSText.copy(_:)), sender) }
    @objc func cutPlain(_ sender: Any?) { plainText(after: #selector(NSText.cut(_:)), sender) }

    private func plainText(after action: Selector, _ sender: Any?) {
        let count = NSPasteboard.general.changeCount
        NSApp.sendAction(action, to: nil, from: sender)
        if NSPasteboard.general.changeCount != count { makePlain() }
    }

    /// The clipboard as it was last made plain, or left as it was.
    private var seen = NSPasteboard.general.changeCount
    private var watch: Timer?

    /// makePlain turns styled text on the clipboard into plain text. Only
    /// while the app is in front: what other apps copy is theirs.
    private func makePlain() {
        let pb = NSPasteboard.general
        defer { seen = pb.changeCount }
        guard pb.changeCount != seen, pb.changeCount != Selection.written, let types = pb.types, let text = pb.string(forType: .string),
              types.contains(.rtf) || types.contains(.html) || types.contains(.rtfd) else { return }
        pb.clearContents()
        pb.setString(text, forType: .string)
    }

    /// Copy from a right-click menu does not go through the Edit menu, so
    /// the clipboard is watched while the app is in front, and once more as
    /// it goes to the back.
    func applicationDidBecomeActive(_ notification: Notification) {
        seen = NSPasteboard.general.changeCount
        watch = Timer.scheduledTimer(withTimeInterval: 0.3, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.makePlain() }
        }
    }

    func applicationWillResignActive(_ notification: Notification) {
        makePlain()
        watch?.invalidate()
        watch = nil
    }

    func applicationWillTerminate(_ notification: Notification) {
        server.stopDownloadAndWait()
        server.stop()
    }

    // MARK: The menu

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        let status = NSMenuItem(title: server.summary, action: nil, keyEquivalent: "")
        status.isEnabled = false
        menu.addItem(status)
        menu.addItem(.separator())
        menu.addItem(NSMenuItem(title: "Open prosemend", action: #selector(openWindow), keyEquivalent: ""))
        let fix = NSMenuItem(title: "Fix Selected Text (\(HotKey.fixKey.label))", action: #selector(fixFromMenu), keyEquivalent: "")
        if hotKey == nil { fix.title = "Fix Selected Text (\(HotKey.fixKey.label) is taken by another app)" }
        menu.addItem(fix)
        let change = NSMenuItem(title: "Change Model…", action: #selector(changeModel), keyEquivalent: "")
        if !server.canChangeModel { change.action = nil }
        menu.addItem(change)
        menu.addItem(NSMenuItem(title: "Open the Dashboard in Terminal", action: #selector(openDashboard), keyEquivalent: ""))
        menu.addItem(NSMenuItem(title: "Restart prosemend", action: #selector(restart), keyEquivalent: ""))
        menu.addItem(.separator())
        menu.addItem(NSMenuItem(title: "Quit prosemend", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q"))
        for i in menu.items where i.action != #selector(NSApplication.terminate(_:)) {
            i.target = self
        }
    }

    @objc func fixFromMenu() {
        // The menu took the focus; give it back so Copy reaches the app.
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 200_000_000)
            await fixSelection()
        }
    }

    @objc func openWindow() { writer.show() }
    @objc func changeModel() {
        server.changeModel()
        writer.show()
    }
    @objc func openDashboard() { server.openDashboard() }
    @objc func restart() { server.restart() }

    // MARK: The panel

    func fixSelection() async {
        if panel.isVisible { closePanel() }
        guard Selection.allowed(prompt: true) else {
            model.reset("")
            model.message = "prosemend needs the Accessibility permission to copy the selected text and paste the result. "
                + "Turn on Prosemend in System Settings → Privacy & Security → Accessibility, then press \(HotKey.fixKey.label) again. "
                + "Or paste the text in the window: Open prosemend, in the menu bar."
            model.askAccess = true
            showPanel()
            return
        }
        // No model yet: the window, where the picker is.
        if server.choice.open {
            writer.show()
            return
        }
        guard let text = await Selection.read(), !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            // Nothing selected: the window, to paste or write a text in.
            writer.show()
            return
        }
        model.reset(text)
        model.run(.fix)
        showPanel()
    }

    private func showPanel() {
        let mouse = NSEvent.mouseLocation
        let screen = NSScreen.screens.first { NSMouseInRect(mouse, $0.frame, false) } ?? NSScreen.main
        let area = screen?.visibleFrame ?? .zero
        let size = panel.frame.size
        topLeft = NSPoint(x: min(max(mouse.x - 40, area.minX + 8), area.maxX - 548),
                          y: min(max(mouse.y - 16, area.minY + size.height + 8), area.maxY - 8))
        panel.setFrameTopLeftPoint(topLeft)
        panel.makeKeyAndOrderFront(nil)
    }

    private func closePanel() {
        panel.orderOut(nil)
    }

    func windowDidResize(_ notification: Notification) {
        // It grows downwards from where it opened, and stays on the screen.
        guard panel.isVisible, let area = panel.screen?.visibleFrame else { return }
        let y = max(topLeft.y, area.minY + panel.frame.height + 8)
        panel.setFrameTopLeftPoint(NSPoint(x: topLeft.x, y: min(y, area.maxY)))
    }

    func windowDidResignKey(_ notification: Notification) {
        // A click elsewhere is a cancel.
        closePanel()
    }

    /// key handles a key in the panel; false lets the panel have it.
    private func key(_ e: NSEvent) -> Bool {
        let cmd = e.modifierFlags.contains(.command)
        switch (e.keyCode, cmd, e.charactersIgnoringModifiers?.lowercased() ?? "") {
        case (53, _, _): // esc
            closePanel()
        case (36, false, _), (76, false, _): // return, enter
            replace()
        case (_, true, "c"):
            copyResult()
        case (_, false, "w"):
            model.explain()
        case let (_, false, k):
            guard let m = Mode.allCases.first(where: { $0.key == k }), model.message == nil else { return false }
            model.run(m)
        default:
            return false
        }
        return true
    }

    private func replace() {
        guard let r = model.current, model.message == nil else { return }
        closePanel()
        if r.text == model.original { return }
        Task { @MainActor in await Selection.replace(with: r.text) }
    }

    private func copyResult() {
        guard let r = model.current else { return }
        Selection.write(r.text, keep: true)
        model.note = "✓ Copied to clipboard"
    }
}

/// render draws the panel with a made-up text into a PNG file, to check its
/// look without the Accessibility permission: Prosemend --render out.png, or
/// the window with a file name that has "window" in it.
@MainActor
func render(to path: String) {
    let server = Supervisor()
    let model = PanelModel(client: server.client, history: HistoryStore())
    model.reset("we was waiting for answer since monday and she dont know about meeting")
    model.results[.fix] = Correction(text: "We were waiting for an answer since Monday, and she doesn't know about the meeting.",
                                     changed: true, engine: "gemma", ms: 1800)
    model.why = whyLines("""
    - "was" → "were": "We" is more than one, so the verb is "were".
    - added "an": "Answer" is one thing you can count, so it needs "an".
    - "dont" → "doesn't": "She" is one person, so it is "doesn't".
    """)
    model.note = "✓ Copied to clipboard"
    model.draft = model.original
    if path.contains("picker") {
        let choice = ModelChoice()
        choice.show(ModelList(dir: NSHomeDirectory() + "/prosemend/models", models: [
            ModelEntry(name: "Gemma 4 E4B instruct", file: "a", size: 4_590_807_392,
                       note: "suggested: Google's newest small model, many languages", page: "https://huggingface.co"),
            ModelEntry(name: "Qwen3.5 4B", file: "b", size: 3_032_091_584,
                       note: "best in a small-model grammar test; thinking is off (-think)", partial: true),
            ModelEntry(name: "Gemma 3 1B instruct", file: "c", size: 806_058_240, note: "smallest and fastest, for a quick test"),
            ModelEntry(name: "Llama-3.2-3B-Instruct-Q4_K_M", file: "d", path: "/m/d", size: 2_019_000_000, catalog: false),
        ]))
        if path.contains("download") {
            choice.download = .init(file: "a", done: 1_234_000_000, total: 4_590_807_392)
        }
        if path.contains("window") {
            server.choice.show(choice.list!)
            server.choice.open = true
            snapshot(WriteView(model: model, server: server, choice: server.choice).frame(width: 980, height: 700), to: path)
        } else {
            snapshot(ModelPicker(choice: choice, use: { _ in }, stop: {}, cancel: {}).frame(width: 600), to: path)
        }
    } else if path.contains("window") {
        snapshot(WriteView(model: model, server: server, choice: server.choice).frame(width: 900, height: 640), to: path)
    } else {
        snapshot(PanelView(model: model, server: server), to: path)
    }
}

/// snapshot draws view as AppKit does on screen, buttons and lists too,
/// into a PNG at twice the size.
@MainActor
func snapshot(_ view: some View, to path: String) {
    let host = NSHostingView(rootView: view)
    host.frame.size = host.fittingSize
    let window = NSWindow(contentRect: host.frame, styleMask: [.titled], backing: .buffered, defer: false)
    window.contentView = host
    host.layoutSubtreeIfNeeded()
    RunLoop.current.run(until: Date().addingTimeInterval(0.3))
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(host.bounds.width * 2),
                               pixelsHigh: Int(host.bounds.height * 2), bitsPerSample: 8, samplesPerPixel: 4,
                               hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    rep.size = host.bounds.size
    host.cacheDisplay(in: host.bounds, to: rep)
    guard let png = rep.representation(using: .png, properties: [:]) else {
        print("cannot render")
        exit(1)
    }
    try? png.write(to: URL(fileURLWithPath: path))
}

// The top level runs on the main thread, which the compiler does not know.
MainActor.assumeIsolated {
    if let i = CommandLine.arguments.firstIndex(of: "--render"), i + 1 < CommandLine.arguments.count {
        render(to: CommandLine.arguments[i + 1])
        exit(0)
    }
    let app = NSApplication.shared
    let delegate = AppDelegate()
    app.delegate = delegate
    app.setActivationPolicy(.accessory)
    app.run()
}

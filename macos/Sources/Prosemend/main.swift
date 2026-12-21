import AppKit
import ProsemendKit
import SwiftUI

/// The app: a menu bar item, the server it runs, and the panel the hot key
/// opens. No Dock icon (LSUIElement), as it is a helper.
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate, NSWindowDelegate {
    let server = Supervisor()
    lazy var model = PanelModel(client: server.client)
    let panel = Panel()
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
        server.start()
    }

    func applicationWillTerminate(_ notification: Notification) {
        server.stop()
    }

    // MARK: The menu

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        let status = NSMenuItem(title: server.summary, action: nil, keyEquivalent: "")
        status.isEnabled = false
        menu.addItem(status)
        menu.addItem(.separator())
        let fix = NSMenuItem(title: "Fix Selected Text (\(HotKey.fixKey.label))", action: #selector(fixFromMenu), keyEquivalent: "")
        if hotKey == nil { fix.title = "Fix Selected Text (\(HotKey.fixKey.label) is taken by another app)" }
        menu.addItem(fix)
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

    @objc func openDashboard() { server.openDashboard() }
    @objc func restart() { server.restart() }

    // MARK: The panel

    func fixSelection() async {
        if panel.isVisible { closePanel() }
        guard Selection.allowed(prompt: true) else {
            model.reset("")
            model.message = "prosemend needs the Accessibility permission to copy the selected text and paste the result. "
                + "Turn on Prosemend in System Settings → Privacy & Security → Accessibility, then press \(HotKey.fixKey.label) again."
            model.askAccess = true
            showPanel()
            return
        }
        guard let text = await Selection.read(), !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            model.reset("")
            model.message = "Select some text first, then press \(HotKey.fixKey.label)."
            showPanel()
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
/// look without the Accessibility permission: Prosemend --render out.png
@MainActor
func render(to path: String) {
    let server = Supervisor()
    let model = PanelModel(client: server.client)
    model.reset("we was waiting for answer since monday and she dont know about meeting")
    model.results[.fix] = Correction(text: "We were waiting for an answer since Monday, and she doesn't know about the meeting.",
                                     changed: true, engine: "gemma", ms: 1800)
    model.why = whyLines("""
    - "was" → "were": "We" is more than one, so the verb is "were".
    - added "an": "Answer" is one thing you can count, so it needs "an".
    - "dont" → "doesn't": "She" is one person, so it is "doesn't".
    """)
    model.note = "✓ Copied to clipboard"
    let view = PanelView(model: model, server: server).padding(20).background(Color(white: 0.85))
    let r = ImageRenderer(content: view)
    r.scale = 2
    guard let img = r.nsImage, let tiff = img.tiffRepresentation,
          let png = NSBitmapImageRep(data: tiff)?.representation(using: .png, properties: [:]) else {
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

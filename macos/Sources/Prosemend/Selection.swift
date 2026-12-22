import AppKit
import ApplicationServices

/// Selection reads and replaces the selected text of the front app with
/// its own Copy and Paste, as there is no other way that works in every app.
/// It needs the Accessibility permission to press the keys, and puts the
/// clipboard back as it was.
enum Selection {
    /// The clipboard's change count after the app last wrote it itself: a
    /// clipboard put back as it was must stay as it was.
    nonisolated(unsafe) static var written = -1

    /// Whether the app may press keys in other apps; asks for it, once, in
    /// System Settings, when prompt is set.
    static func allowed(prompt: Bool) -> Bool {
        let key = kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String
        return AXIsProcessTrustedWithOptions([key: prompt] as CFDictionary)
    }

    static func openSettings() {
        NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")!)
    }

    /// The selected text, or nil when the app copied nothing.
    @MainActor
    static func read() async -> String? {
        let pb = NSPasteboard.general
        let saved = Snapshot(pb)
        let count = pb.changeCount
        await modifiersUp()
        press(key: 8) // C
        for _ in 0 ..< 20 where pb.changeCount == count {
            try? await Task.sleep(nanoseconds: 25_000_000)
        }
        guard pb.changeCount != count else { return nil }
        let text = pb.string(forType: .string)
        saved.restore(to: pb)
        return text
    }

    /// replace pastes text over the selection of the front app.
    @MainActor
    static func replace(with text: String) async {
        let pb = NSPasteboard.general
        let saved = Snapshot(pb)
        write(text, to: pb, keep: false)
        await modifiersUp()
        press(key: 9) // V
        // The app reads the clipboard when it handles the key, a moment later.
        try? await Task.sleep(nanoseconds: 500_000_000)
        saved.restore(to: pb)
    }

    /// write puts text on the clipboard. A text only passing through is
    /// marked, so clipboard managers that follow nspasteboard.org skip it.
    static func write(_ text: String, to pb: NSPasteboard = .general, keep: Bool) {
        pb.clearContents()
        let item = NSPasteboardItem()
        item.setString(text, forType: .string)
        if !keep {
            item.setString("", forType: NSPasteboard.PasteboardType("org.nspasteboard.TransientType"))
            item.setString("", forType: NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType"))
        }
        pb.writeObjects([item])
        written = pb.changeCount
    }

    /// press presses ⌘ and key in the front app.
    private static func press(key: CGKeyCode) {
        let src = CGEventSource(stateID: .combinedSessionState)
        for down in [true, false] {
            let e = CGEvent(keyboardEventSource: src, virtualKey: key, keyDown: down)
            e?.flags = .maskCommand
            e?.post(tap: .cghidEventTap)
        }
    }

    /// modifiersUp waits, up to a second, until the hot key's ⌃⌥ are let go,
    /// so the front app sees ⌘C and not ⌃⌥⌘C.
    private static func modifiersUp() async {
        let held: CGEventFlags = [.maskControl, .maskAlternate, .maskCommand, .maskShift]
        for _ in 0 ..< 20 where !CGEventSource.flagsState(.combinedSessionState).intersection(held).isEmpty {
            try? await Task.sleep(nanoseconds: 50_000_000)
        }
    }
}

/// Snapshot is what the clipboard held, every item in every type.
private struct Snapshot {
    let items: [[NSPasteboard.PasteboardType: Data]]

    init(_ pb: NSPasteboard) {
        items = (pb.pasteboardItems ?? []).map { item in
            var d: [NSPasteboard.PasteboardType: Data] = [:]
            for t in item.types {
                d[t] = item.data(forType: t)
            }
            return d
        }
    }

    func restore(to pb: NSPasteboard) {
        pb.clearContents()
        let objects = items.map { d -> NSPasteboardItem in
            let item = NSPasteboardItem()
            for (t, data) in d {
                item.setData(data, forType: t)
            }
            return item
        }
        if !objects.isEmpty { pb.writeObjects(objects) }
        Selection.written = pb.changeCount
    }
}

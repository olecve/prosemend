import ProsemendKit
import SwiftUI

/// ResultView is what prosemend made of a text in the chosen mode: progress,
/// an error, or the result as a word diff with its warnings, then Why. The
/// panel and the window share it.
struct ResultView: View {
    @ObservedObject var model: PanelModel
    /// A long result scrolls in this height; nil leaves scrolling to the
    /// view around it.
    var scrollHeight: CGFloat?

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            result
            if model.whyRunning {
                working("The model is explaining the changes…")
            }
            if let why = model.why {
                WhyList(lines: why)
            }
        }
    }

    @ViewBuilder private var result: some View {
        if model.running.contains(model.mode) {
            working(model.mode.working)
        } else if let err = model.errors[model.mode] {
            Label(err, systemImage: "xmark.octagon").foregroundStyle(.red)
        } else if let r = model.current {
            // A long result scrolls; a short one, most of them, is just text.
            if let h = scrollHeight, r.text.count + model.original.count > 900 || r.text.filter({ $0 == "\n" }).count > 8 {
                ScrollView { diff(r) }.frame(height: h)
            } else {
                diff(r)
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
    }

    private func working(_ text: String) -> some View {
        HStack(spacing: 8) {
            ProgressView().controlSize(.small)
            Text(text).foregroundStyle(.secondary)
        }
    }

    private func diff(_ r: Correction) -> some View {
        Text(diffText(model.original, r.text))
            .font(.body)
            .lineSpacing(2)
            .textSelection(.enabled)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func changes(_ r: Correction) -> String {
        let n = changeCount(wordDiff(model.original, r.text))
        return n == 1 ? "1 change" : "\(n) changes"
    }

    private func seconds(_ ms: Int) -> String {
        ms < 1000 ? "\(ms) ms" : String(format: "%.1f s", Double(ms) / 1000)
    }
}

/// WhyList shows each change in bold with its reason beside it.
struct WhyList: View {
    let lines: [WhyLine]

    var body: some View {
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
}

/// diffText is new with the removed words of old struck through in red and
/// the added ones in green, underlined for those who cannot tell red from
/// green.
func diffText(_ old: String, _ new: String) -> AttributedString {
    var out = AttributedString()
    for part in wordDiff(old, new) {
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

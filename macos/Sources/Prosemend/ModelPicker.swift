import AppKit
import ProsemendKit
import SwiftUI

/// ModelChoice is the picker's state: the models `prosemend models` lists,
/// the selected one, and a running download.
@MainActor
final class ModelChoice: ObservableObject {
    struct Download: Equatable {
        var file: String
        var done: Int64 = 0
        var total: Int64 = 0
        /// What the download does, like resuming after a drop.
        var status: String?
    }

    @Published var list: ModelList?
    @Published var selected: String?
    @Published var download: Download?
    /// Why the list or the last download failed.
    @Published var error: String?
    /// The picker shows over the window: on first run, or from Change Model.
    @Published var open = false
    /// A model runs, so the picker can be closed without choosing.
    @Published var canCancel = false

    var selectedEntry: ModelEntry? { list?.models.first { $0.file == selected } }

    func show(_ list: ModelList) {
        self.list = list
        if selected == nil || !list.models.contains(where: { $0.file == selected }) {
            selected = list.suggested?.file
        }
    }
}

/// ModelPicker lists the models to start, or download first, as the
/// dashboard's picker does.
struct ModelPicker: View {
    @ObservedObject var choice: ModelChoice
    var use: (ModelEntry) -> Void
    var stop: () -> Void
    var cancel: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Choose a model").font(.title2.bold())
            Text("""
            prosemend corrects your texts with a language model that runs on this Mac, so they never leave it. \
            A model is downloaded once.
            """)
            .foregroundStyle(.secondary)
            .fixedSize(horizontal: false, vertical: true)
            if let list = choice.list {
                ScrollView {
                    VStack(spacing: 0) {
                        ForEach(list.models) { m in
                            row(m)
                            if m.id != list.models.last?.id { Divider().padding(.leading, 34) }
                        }
                    }
                }
                .background(Color(nsColor: .textBackgroundColor), in: RoundedRectangle(cornerRadius: 8))
                .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(.separator))
                Text("Saved in \((list.dir as NSString).abbreviatingWithTildeInPath)")
                    .font(.caption).foregroundStyle(.secondary).textSelection(.enabled)
            } else if choice.error == nil {
                ProgressView().frame(maxWidth: .infinity)
            }
            if let error = choice.error {
                Label(error, systemImage: "exclamationmark.triangle").foregroundStyle(.red)
                    .fixedSize(horizontal: false, vertical: true)
            }
            footer
        }
        .padding(20)
    }

    private func row(_ m: ModelEntry) -> some View {
        let selected = choice.selected == m.file
        return HStack(alignment: .firstTextBaseline, spacing: 10) {
            Image(systemName: selected ? "largecircle.fill.circle" : "circle")
                .foregroundStyle(selected ? Color.accentColor : .secondary)
            VStack(alignment: .leading, spacing: 3) {
                HStack(alignment: .firstTextBaseline) {
                    Text(m.name).fontWeight(.semibold)
                    if m.file == choice.list?.last { tag("last used", .secondary) }
                    Spacer()
                    if m.downloaded {
                        tag("downloaded", .green)
                    } else if m.partial == true {
                        tag("stopped", .orange)
                    }
                    Text(size(m.size)).monospacedDigit().foregroundStyle(.secondary)
                }
                if let note = m.note, !note.isEmpty {
                    Text(note).font(.callout).foregroundStyle(.secondary)
                } else if !m.catalog {
                    Text("your own file in the models folder").font(.callout).foregroundStyle(.secondary)
                }
                if selected, let page = m.page, let url = URL(string: page) {
                    Link("About this model ↗", destination: url).font(.callout)
                }
                if let d = choice.download, d.file == m.file { progress(d) }
            }
        }
        .padding(.horizontal, 12).padding(.vertical, 9)
        .background(selected ? Color.accentColor.opacity(0.08) : .clear)
        .contentShape(Rectangle())
        .onTapGesture { choice.selected = m.file }
        .onTapGesture(count: 2) {
            choice.selected = m.file
            if choice.download == nil { use(m) }
        }
    }

    private func tag(_ text: String, _ color: Color) -> some View {
        Text(text).font(.caption)
            .padding(.horizontal, 6).padding(.vertical, 1)
            .foregroundStyle(color)
            .overlay(Capsule().strokeBorder(color.opacity(0.5)))
    }

    private func progress(_ d: ModelChoice.Download) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            if d.total > 0 {
                ProgressView(value: Double(d.done), total: Double(d.total))
                Text("\(size(d.done)) of \(size(d.total))").font(.caption).monospacedDigit().foregroundStyle(.secondary)
            } else {
                ProgressView().progressViewStyle(.linear)
            }
            if let s = d.status { Text(s).font(.caption).foregroundStyle(.orange) }
        }
        .padding(.top, 4)
    }

    private var footer: some View {
        HStack {
            if choice.download != nil {
                Text("You can stop the download; it goes on from there next time.")
                    .font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            if choice.canCancel, choice.download == nil {
                Button("Cancel", action: cancel).keyboardShortcut(.cancelAction)
            }
            if choice.download != nil {
                Button("Stop Download", action: stop)
            } else if let m = choice.selectedEntry {
                Button(action: { use(m) }) {
                    Text(m.downloaded ? "Start" : m.partial == true ? "Resume Download" : "Download \(size(m.size))")
                        .padding(.horizontal, 4)
                }
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
            }
        }
    }
}

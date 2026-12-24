import Foundation

/// A model the app can start, or download first: a line of
/// `prosemend models` (ADR 0019).
public struct ModelEntry: Decodable, Equatable, Identifiable, Sendable {
    public var name: String
    public var file: String
    /// Set when the file is in the models folder.
    public var path: String?
    public var size: Int64
    public var note: String?
    public var page: String?
    /// A catalog model, which `prosemend download` can fetch.
    public var catalog: Bool
    /// A stopped download, which resumes where it stopped.
    public var partial: Bool?

    public var id: String { file }
    public var downloaded: Bool { path != nil }

    public init(name: String, file: String, path: String? = nil, size: Int64, note: String? = nil,
                page: String? = nil, catalog: Bool = true, partial: Bool? = nil) {
        self.name = name
        self.file = file
        self.path = path
        self.size = size
        self.note = note
        self.page = page
        self.catalog = catalog
        self.partial = partial
    }
}

/// What `prosemend models` prints.
public struct ModelList: Decodable, Equatable, Sendable {
    public var dir: String
    /// The file of the model that loaded last, if it is still there.
    public var last: String?
    public var models: [ModelEntry]

    public init(dir: String, last: String? = nil, models: [ModelEntry]) {
        self.dir = dir
        self.last = last
        self.models = models
    }

    /// name is the model's name for the server's engine, as the catalog has
    /// it: the file without .gguf for the user's own.
    public func name(engine: String) -> String {
        let file = modelFile(engine: engine)
        return models.first { $0.file == file }?.name ?? (file as NSString).deletingPathExtension
    }

    public static func parse(_ data: Data) throws -> ModelList { try JSONDecoder().decode(ModelList.self, from: data) }

    /// The model to select first: the last one, else the first downloaded
    /// one, else the first of the catalog, which is the suggested one.
    public var suggested: ModelEntry? {
        models.first { $0.file == last } ?? models.first(where: \.downloaded) ?? models.first
    }
}

/// A line of `prosemend download`.
public struct DownloadLine: Decodable, Equatable, Sendable {
    public var done: Int64?
    public var total: Int64?
    public var status: String?
    public var path: String?

    /// parse reads one line; nil for a line that is not one.
    public static func parse(_ line: String) -> DownloadLine? {
        try? JSONDecoder().decode(DownloadLine.self, from: Data(line.utf8))
    }
}

/// modelFile is the model's file in the engine name /health gives:
/// "llama-server (gemma.gguf)" → "gemma.gguf". Other names stay as they are.
public func modelFile(engine: String) -> String {
    guard engine.hasSuffix(")"), let open = engine.firstIndex(of: "(") else { return engine }
    return String(engine[engine.index(after: open) ..< engine.index(before: engine.endIndex)])
}

/// size is bytes as people read them: "4.6 GB", "806 MB".
public func size(_ bytes: Int64) -> String {
    let gb = Double(bytes) / 1e9
    if gb >= 1 { return String(format: "%.1f GB", gb) }
    return String(format: "%.0f MB", Double(bytes) / 1e6)
}

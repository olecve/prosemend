import Foundation

/// The answer of POST /<mode>, as internal/server's Response.
public struct Correction: Decodable, Equatable, Sendable {
    public var id: String
    public var text: String
    public var changed: Bool
    /// Set when fix kept the original because the answer changed too much,
    /// or changed the meaning; reason says why.
    public var rejected: Bool
    public var reason: String
    /// What to check in a rewrite (every mode but fix), or "".
    public var warning: String
    public var engine: String
    public var ms: Int

    public init(id: String = "", text: String, changed: Bool, rejected: Bool = false, reason: String = "",
                warning: String = "", engine: String = "", ms: Int = 0) {
        self.id = id
        self.text = text
        self.changed = changed
        self.rejected = rejected
        self.reason = reason
        self.warning = warning
        self.engine = engine
        self.ms = ms
    }

    enum CodingKeys: String, CodingKey { case id, text, changed, rejected, reason, warning, engine, ms }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        text = try c.decode(String.self, forKey: .text)
        changed = try c.decodeIfPresent(Bool.self, forKey: .changed) ?? false
        rejected = try c.decodeIfPresent(Bool.self, forKey: .rejected) ?? false
        reason = try c.decodeIfPresent(String.self, forKey: .reason) ?? ""
        warning = try c.decodeIfPresent(String.self, forKey: .warning) ?? ""
        engine = try c.decodeIfPresent(String.self, forKey: .engine) ?? ""
        ms = try c.decodeIfPresent(Int.self, forKey: .ms) ?? 0
    }
}

/// How the server is doing, from GET /health.
public enum Health: Equatable, Sendable {
    case ready
    /// 503: it runs, but its engine is loading or failed.
    case notReady
    /// Nothing answers on the port.
    case down
}

public enum ClientError: Error, Equatable, LocalizedError {
    /// The server answered {"error": message} with status.
    case server(status: Int, message: String)
    case badAnswer

    public var errorDescription: String? {
        switch self {
        case let .server(_, message): return message
        case .badAnswer: return "prosemend gave an answer the app does not understand"
        }
    }
}

/// Calls a prosemend server on 127.0.0.1. Texts never follow a redirect and
/// never touch a disk cache.
public final class Client: Sendable {
    public let base: URL
    private let session: URLSession

    /// A configuration and a short timeout are for tests, which stub the
    /// network. A small model can take a minute on a long text.
    public init(port: Int = 8090, configuration: URLSessionConfiguration = .ephemeral, timeout: TimeInterval = 120) {
        base = URL(string: "http://127.0.0.1:\(port)")!
        configuration.urlCache = nil
        configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
        configuration.timeoutIntervalForRequest = timeout
        session = URLSession(configuration: configuration)
    }

    public func correct(mode: String, text: String) async throws -> Correction {
        try await post(path: mode, body: ["text": text], as: Correction.self)
    }

    /// Why each change from text to corrected was made: a line per change.
    public func explain(text: String, corrected: String) async throws -> String {
        struct Answer: Decodable { var text: String }
        return try await post(path: "explain", body: ["text": text, "corrected": corrected], as: Answer.self).text
    }

    public func health() async -> Health { await status().health }

    /// status is health and the server's engine: the model's file name, or
    /// "fake". The engine is nil when nothing answers.
    public func status() async -> (health: Health, engine: String?) {
        var req = URLRequest(url: base.appendingPathComponent("health"))
        req.timeoutInterval = 2
        guard let (data, resp) = try? await session.data(for: req, delegate: NoRedirects()),
              let http = resp as? HTTPURLResponse else { return (.down, nil) }
        let engine = (try? JSONDecoder().decode([String: String].self, from: data))?["engine"]
        return (http.statusCode == 200 ? .ready : .notReady, engine)
    }

    private func post<T: Decodable>(path: String, body: [String: String], as: T.Type) async throws -> T {
        var req = URLRequest(url: base.appendingPathComponent(path))
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONEncoder().encode(body)
        let (data, resp) = try await session.data(for: req, delegate: NoRedirects())
        guard let http = resp as? HTTPURLResponse else { throw ClientError.badAnswer }
        guard http.statusCode == 200 else {
            let message = (try? JSONDecoder().decode(Failure.self, from: data))?.error ?? "HTTP \(http.statusCode)"
            throw ClientError.server(status: http.statusCode, message: message)
        }
        guard let answer = try? JSONDecoder().decode(T.self, from: data) else { throw ClientError.badAnswer }
        return answer
    }
}

/// The body of an error answer.
private struct Failure: Decodable { var error: String }

/// Refuses redirects: a text goes to prosemend and nowhere else.
private final class NoRedirects: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest) async -> URLRequest? {
        nil
    }
}

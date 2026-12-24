import Foundation
import Testing
@testable import ProsemendKit

/// Answers the client's requests in place of a server. The tests that use it
/// run one at a time, as it is shared.
final class Stub: URLProtocol {
    struct Answer {
        var status = 200
        var body = ""
        var redirect: URL?
    }

    nonisolated(unsafe) static var answer = Answer()
    nonisolated(unsafe) static var requests: [URLRequest] = []

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        var req = request
        // URLSession hands the body over as a stream.
        if req.httpBody == nil, let stream = req.httpBodyStream {
            stream.open()
            var data = Data()
            var buf = [UInt8](repeating: 0, count: 4096)
            while stream.hasBytesAvailable {
                let n = stream.read(&buf, maxLength: buf.count)
                if n <= 0 { break }
                data.append(buf, count: n)
            }
            stream.close()
            req.httpBody = data
        }
        Stub.requests.append(req)
        let a = Stub.answer
        if let to = a.redirect {
            let resp = HTTPURLResponse(url: request.url!, statusCode: 307, httpVersion: nil, headerFields: ["Location": to.absoluteString])!
            // The session asks the client whether to follow, and loads the
            // new request with a new Stub if it does.
            client?.urlProtocol(self, wasRedirectedTo: URLRequest(url: to), redirectResponse: resp)
            return
        }
        let resp = HTTPURLResponse(url: request.url!, statusCode: a.status, httpVersion: nil, headerFields: nil)!
        client?.urlProtocol(self, didReceive: resp, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(a.body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}

private func stubbed(_ answer: Stub.Answer) -> Client {
    Stub.answer = answer
    Stub.requests = []
    let config = URLSessionConfiguration.ephemeral
    config.protocolClasses = [Stub.self]
    return Client(port: 8090, configuration: config, timeout: 2)
}

@Suite(.serialized) struct ClientTests {
    @Test func correctSendsTheTextAndReadsTheAnswer() async throws {
        let c = stubbed(.init(body: #"{"id":"r1","text":"the cat","changed":true,"engine":"fake","ms":151}"#))
        let got = try await c.correct(mode: "fix", text: "teh cat")
        #expect(got == Correction(id: "r1", text: "the cat", changed: true, engine: "fake", ms: 151))
        let req = try #require(Stub.requests.first)
        #expect(req.url?.absoluteString == "http://127.0.0.1:8090/fix")
        #expect(req.httpMethod == "POST")
        #expect(String(data: req.httpBody ?? Data(), encoding: .utf8) == #"{"text":"teh cat"}"#)
    }

    @Test func aKeptOriginalSaysWhy() async throws {
        let c = stubbed(.init(body: #"{"text":"we pay 1000","changed":false,"rejected":true,"reason":"changes a number"}"#))
        let got = try await c.correct(mode: "fix", text: "we pay 1000")
        #expect(got.rejected && got.reason == "changes a number" && got.text == "we pay 1000")
    }

    @Test func serverErrorsCarryTheirMessage() async {
        let c = stubbed(.init(status: 503, body: #"{"error":"no engine is ready"}"#))
        await #expect(throws: ClientError.server(status: 503, message: "no engine is ready")) {
            try await c.correct(mode: "fix", text: "x")
        }
        let d = stubbed(.init(status: 500, body: "oops"))
        await #expect(throws: ClientError.server(status: 500, message: "HTTP 500")) {
            try await d.correct(mode: "fix", text: "x")
        }
    }

    @Test func explainReadsTheLines() async throws {
        let c = stubbed(.init(body: #"{"text":"- \"teh\" → \"the\": a typo.","engine":"fake","ms":3}"#))
        #expect(try await c.explain(text: "teh", corrected: "the") == #"- "teh" → "the": a typo."#)
        let body = String(data: Stub.requests.first?.httpBody ?? Data(), encoding: .utf8) ?? ""
        #expect(body.contains(#""corrected":"the""#) && Stub.requests.first?.url?.path == "/explain")
    }

    @Test func healthTellsReadyFromLoading() async {
        #expect(await stubbed(.init(status: 200, body: "ok")).health() == .ready)
        #expect(await stubbed(.init(status: 503, body: "loading")).health() == .notReady)
        let s = await stubbed(.init(status: 200, body: #"{"status":"ok","engine":"g.gguf"}"#)).status()
        #expect(s.health == .ready && s.engine == "g.gguf")
    }

    @Test func aTextNeverFollowsARedirect() async {
        let c = stubbed(.init(redirect: URL(string: "http://example.com/fix")!))
        _ = try? await c.correct(mode: "fix", text: "secret")
        #expect(Stub.requests.count == 1)
        #expect(Stub.requests.allSatisfy { $0.url?.host == "127.0.0.1" })
    }
}

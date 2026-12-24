import Foundation
import Testing
@testable import ProsemendKit

@Test func modelListReadsWhatProsemendModelsPrints() throws {
    let json = """
    {
      "dir": "/pkg/models",
      "last": "mine.gguf",
      "models": [
        {"name": "Gemma", "file": "g.gguf", "size": 4590807392, "note": "suggested", "page": "https://x", "catalog": true},
        {"name": "Qwen", "file": "q.gguf", "size": 3032091584, "catalog": true, "partial": true},
        {"name": "mine", "file": "mine.gguf", "path": "/pkg/models/mine.gguf", "size": 12, "catalog": false}
      ]
    }
    """
    let list = try ModelList.parse(Data(json.utf8))
    #expect(list.dir == "/pkg/models")
    #expect(list.models.map(\.downloaded) == [false, false, true])
    #expect(list.models[1].partial == true)
    #expect(list.suggested?.file == "mine.gguf")
}

@Test func suggestedFallsBackToADownloadedModelThenTheFirst() {
    let catalog = ModelEntry(name: "A", file: "a.gguf", size: 1)
    let have = ModelEntry(name: "B", file: "b.gguf", path: "/m/b.gguf", size: 1)
    #expect(ModelList(dir: "/m", last: "gone.gguf", models: [catalog, have]).suggested == have)
    #expect(ModelList(dir: "/m", models: [catalog]).suggested == catalog)
    #expect(ModelList(dir: "/m", models: []).suggested == nil)
}

@Test func downloadLinesAndSizes() {
    #expect(DownloadLine.parse(#"{"done":5,"total":10}"#) == DownloadLine(done: 5, total: 10))
    #expect(DownloadLine.parse(#"{"path":"/m/a.gguf"}"#)?.path == "/m/a.gguf")
    #expect(DownloadLine.parse("prosemend: download failed") == nil)
    #expect(size(4_590_807_392) == "4.6 GB")
    #expect(size(806_058_240) == "806 MB")
    #expect(Setup.arguments(port: 8090, model: "/m/a.gguf") == ["-plain", "-engine", "llama", "-model", "/m/a.gguf", "-port", "8090"])
}

@Test func aClearedStatusIsEmpty() {
    #expect(DownloadLine.parse(#"{"status":""}"#) == DownloadLine(status: ""))
    #expect(DownloadLine.parse(#"{"done":0,"total":-1}"#) == DownloadLine(done: 0, total: -1))
}

@Test func theRunningModelsName() {
    let list = ModelList(dir: "/m", models: [ModelEntry(name: "Gemma 3 4B instruct", file: "gemma.gguf", size: 1)])
    #expect(modelFile(engine: "llama-server (gemma.gguf)") == "gemma.gguf")
    #expect(list.name(engine: "llama-server (gemma.gguf)") == "Gemma 3 4B instruct")
    #expect(list.name(engine: "llama-server (mine.gguf)") == "mine")
    #expect(list.name(engine: "fake") == "fake")
}

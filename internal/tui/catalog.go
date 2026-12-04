package tui

// CatalogModel is a model the picker offers to download.
type CatalogModel struct {
	Name string
	File string // saved under this name in the models folder
	URL  string
	Size int64 // bytes, for display
	Note string
	// Page is the model's page on Hugging Face, shown under the selected
	// row, to read about it before a multi-GB download.
	Page string
}

// Catalog is the picker's download list; the first entry is the suggested
// one. All files are public, ungated GGUF files on Hugging Face that
// llama-server loads. URLs and sizes were checked with curl -sIL on
// 2026-12-04 (the Gemma 3 files on 2026-12-02).
var Catalog = []CatalogModel{
	{
		Name: "Gemma 4 E4B instruct",
		File: "gemma-4-E4B-it-Q4_0.gguf",
		URL:  "https://huggingface.co/ggml-org/gemma-4-E4B-it-GGUF/resolve/main/gemma-4-E4B-it-Q4_0.gguf",
		Size: 4590807392,
		Note: "suggested: Google's newest small model, many languages",
		Page: "https://huggingface.co/ggml-org/gemma-4-E4B-it-GGUF",
	},
	{
		Name: "Qwen3.5 4B",
		File: "Qwen3.5-4B-Q4_K_M.gguf",
		URL:  "https://huggingface.co/ggml-org/Qwen3.5-4B-GGUF/resolve/main/Qwen3.5-4B-Q4_K_M.gguf",
		Size: 3032091584,
		Note: "best in a small-model grammar test; thinking is off (-think)",
		Page: "https://huggingface.co/ggml-org/Qwen3.5-4B-GGUF",
	},
	{
		Name: "Karen the Editor 7B (strict)",
		File: "karen_theeditor_v2_strict_mistral_7b.Q4_K_M.gguf",
		URL:  "https://huggingface.co/TheBloke/Karen_TheEditor_V2_STRICT_Mistral_7B-GGUF/resolve/main/karen_theeditor_v2_strict_mistral_7b.Q4_K_M.gguf",
		Size: 4368450752,
		Note: "trained only for grammar and spelling, keeps your wording; US English",
		Page: "https://huggingface.co/FPHam/Karen_TheEditor_V2_STRICT_Mistral_7B",
	},
	{
		Name: "Gemma 3 4B instruct",
		File: "gemma-3-4b-it-Q4_K_M.gguf",
		URL:  "https://huggingface.co/ggml-org/gemma-3-4b-it-GGUF/resolve/main/gemma-3-4b-it-Q4_K_M.gguf",
		Size: 2489757856,
		Note: "the previous default, smaller",
		Page: "https://huggingface.co/ggml-org/gemma-3-4b-it-GGUF",
	},
	{
		Name: "Gemma 3 1B instruct",
		File: "gemma-3-1b-it-Q4_K_M.gguf",
		URL:  "https://huggingface.co/ggml-org/gemma-3-1b-it-GGUF/resolve/main/gemma-3-1b-it-Q4_K_M.gguf",
		Size: 806058240,
		Note: "smallest and fastest, for a quick test",
		Page: "https://huggingface.co/ggml-org/gemma-3-1b-it-GGUF",
	},
}

package tui

// CatalogModel is a model the picker offers to download.
type CatalogModel struct {
	Name string
	File string // saved under this name in the models folder
	URL  string
	Size int64 // bytes, for display
	Note string
}

// Catalog is the picker's download list. All files are public, ungated
// GGUF files on Hugging Face that llama-server loads. URLs and sizes were
// checked with curl -sIL on 2026-12-02.
var Catalog = []CatalogModel{
	{
		Name: "Gemma 3 4B instruct",
		File: "gemma-3-4b-it-Q4_K_M.gguf",
		URL:  "https://huggingface.co/ggml-org/gemma-3-4b-it-GGUF/resolve/main/gemma-3-4b-it-Q4_K_M.gguf",
		Size: 2489757856,
		Note: "suggested default",
	},
	{
		Name: "Llama 3.2 3B instruct",
		File: "Llama-3.2-3B-Instruct-Q4_K_M.gguf",
		URL:  "https://huggingface.co/bartowski/Llama-3.2-3B-Instruct-GGUF/resolve/main/Llama-3.2-3B-Instruct-Q4_K_M.gguf",
		Size: 2019377696,
		Note: "a little smaller, to compare",
	},
	{
		Name: "Gemma 3 1B instruct",
		File: "gemma-3-1b-it-Q4_K_M.gguf",
		URL:  "https://huggingface.co/ggml-org/gemma-3-1b-it-GGUF/resolve/main/gemma-3-1b-it-Q4_K_M.gguf",
		Size: 806058240,
		Note: "smallest and fastest, for a quick test",
	},
}

package engine

import "strings"

// Message is one chat message in the OpenAI-compatible format that
// llama-server accepts.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

const fixPrompt = `You are a careful proofreader. Correct spelling mistakes, grammar mistakes, punctuation, and missing or wrong articles (a, an, the) in the text the user sends.

Rules:
- Do not change word choice, tone or meaning.
- Do not add or remove sentences.
- Keep line breaks, lists, Markdown, code, names and URLs exactly as they are.
- If the text has no mistakes, return it unchanged.
- Reply with the corrected text only. No quotes, no explanations.`

const polishPrompt = `You are an editor. Rewrite the text the user sends so it reads clearly and naturally in English.

Rules:
- Fix spelling, grammar, punctuation and articles (a, an, the).
- Keep the meaning, the facts and the level of formality.
- Prefer short sentences and common words. Do not add new content.
- Keep line breaks, lists, Markdown, code, names and URLs as they are.
- Reply with the rewritten text only. No quotes, no explanations.`

// Messages returns the chat messages for req.
func Messages(req Request) []Message {
	system := fixPrompt
	if req.Mode == ModePolish {
		system = polishPrompt
		if style := strings.TrimSpace(req.Style); style != "" {
			system += "\n\nMatch the style of these examples of the author's own writing:\n\n" + style
		}
	}
	return []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: req.Text},
	}
}

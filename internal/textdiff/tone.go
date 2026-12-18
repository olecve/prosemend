package textdiff

import "regexp"

var (
	informalRE = regexp.MustCompile(`(?i)\b(u|ur|pls|plz|asap|gonna|wanna|lol|hey|thx|ok|yeah|btw|cool)\b|[a-z]+n['’]t\b|[a-z]+['’](ll|re|ve|m|d)\b|!`)
	// Not "please" or "could you": a friendly request has them too.
	formalRE = regexp.MustCompile(`(?i)\b(kindly|regards|dear|sincerely|appreciate|i would like|as soon as possible|furthermore|however|therefore)\b`)
	emojiRE  = regexp.MustCompile(`[\x{1F300}-\x{1FAFF}\x{2600}-\x{27BF}]`)
)

// Informal counts the signs of informal writing in s: slang, contractions,
// "!" and emoji. It is a rough count, to compare two versions of a text.
func Informal(s string) int {
	return len(informalRE.FindAllString(s, -1)) + len(emojiRE.FindAllString(s, -1))
}

// ToneSteps is the number of Tone levels.
const ToneSteps = 7

// Tone places s from 0 (casual) to ToneSteps-1 (formal), from the signs of
// informal writing and of formal phrases in it. The middle is neither. Like
// Informal, it is rough, and means most when two versions are compared.
func Tone(s string) int {
	return min(max(ToneSteps/2+len(formalRE.FindAllString(s, -1))-Informal(s), 0), ToneSteps-1)
}

// WordCount is the number of words in s.
func WordCount(s string) int { return countWords(s) }

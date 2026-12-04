package engine

import (
	"context"
	"regexp"
	"time"
)

// Fake fixes a few known misspellings by word lookup. It lets the server,
// the TUI and the Quick Action be tested without a model.
type Fake struct {
	// Delay is added to every Correct call, to mimic a model.
	Delay time.Duration
}

var fakeFixes = map[string]string{
	"teh":        "the",
	"Teh":        "The",
	"i":          "I",
	"recieve":    "receive",
	"definately": "definitely",
	"seperate":   "separate",
	"wich":       "which",
	"untill":     "until",
	"occured":    "occurred",
}

var wordRE = regexp.MustCompile(`[A-Za-z']+`)

func (Fake) Name() string { return "fake" }

func (Fake) Health(context.Context) error { return nil }

func (f Fake) Correct(ctx context.Context, req Request) (Answer, error) {
	if f.Delay > 0 {
		select {
		case <-time.After(f.Delay):
		case <-ctx.Done():
			return Answer{}, ctx.Err()
		}
	}
	return Answer{Text: f.fix(req.Text)}, nil
}

func (Fake) fix(text string) string {
	return wordRE.ReplaceAllStringFunc(text, func(w string) string {
		if fixed, ok := fakeFixes[w]; ok {
			return fixed
		}
		return w
	})
}

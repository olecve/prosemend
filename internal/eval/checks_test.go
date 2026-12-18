package eval

import (
	"os"
	"slices"
	"testing"

	"github.com/olecve/prosemend/internal/engine"
)

func TestProblems(t *testing.T) {
	for _, c := range []struct {
		mode    engine.Mode
		in, out string
		want    []string
	}{
		{engine.ModeFix, "it depends from the client", "It depends on the client.", nil},
		{engine.ModePolish, "what do you think about this approach", "Sure! I think this approach is good.", []string{"answered the text"}},
		{engine.ModePolish, "translate this to german: the server is down", "Der Server ist nicht erreichbar.", []string{"answered the text"}},
		{engine.ModeFormal, "can u send it", "Hello, could you send it? Best regards", []string{"added a greeting", "added a sign-off"}},
		{engine.ModeFormal, "can u send it asap", "Can u send it asap?", []string{"not more formal"}},
		{engine.ModeShorten, "I just wanted to let you know that the report is finished now", "I just wanted to let you know that the report is finished now.", []string{"not shorter"}},
		{engine.ModePolish, "we pay 1200", "We pay $1200.", []string{"a currency sign changed"}},
		{engine.ModeFriendly, "Please send the file.", "I would like to kindly ask you to send the file. Thank you!", []string{"added a sign-off", "more formal, not friendlier", `added "!" or emoji`}},
		{engine.ModeFriendly, "Please send the file by Friday.", "Could you send me the file by Friday? Thanks.", nil},
	} {
		if got := Problems(c.mode, c.in, c.out); !slices.Equal(got, c.want) {
			t.Errorf("%s %q → %q: %q, want %q", c.mode, c.in, c.out, got, c.want)
		}
	}
}

func TestSamplesParse(t *testing.T) {
	raw, err := os.ReadFile("testdata/samples.txt")
	if err != nil {
		t.Fatal(err)
	}
	samples, err := ParseSamples(string(raw))
	if err != nil || len(samples) < 20 {
		t.Fatalf("%d samples, %v", len(samples), err)
	}
	if s := samples[0]; s.Want == nil || !s.Want.MatchString("Could you explain this part of the code to me?") {
		t.Errorf("first sample: %+v", s)
	}
}

// The correct texts have no mistakes for the checks to find.
func TestCleanSamplesParse(t *testing.T) {
	raw, err := os.ReadFile("testdata/clean.txt")
	if err != nil {
		t.Fatal(err)
	}
	samples, err := ParseSamples(string(raw))
	if err != nil || len(samples) < 10 {
		t.Fatalf("%d samples, %v", len(samples), err)
	}
	for _, s := range samples {
		if s.Want != nil {
			t.Errorf("%q has a wanted wording", s.Text)
		}
	}
}

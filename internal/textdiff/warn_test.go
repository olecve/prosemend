package textdiff

import (
	"slices"
	"testing"
)

func TestWarnings(t *testing.T) {
	const finnish = "moikka, voisitko ehkä katsoa tätä mun pull requestia tänään kun ehdit, siinä on 2 tiedostoa"
	for _, c := range []struct {
		a, b string
		want []string
	}{
		// Good rewrites.
		{"there is still 3 bugs, so thursday 14 is better", "Thursday, the 14th, is better: three bugs are open.", nil},
		{"I am not able to come, doctor at 9:30", "I am unable to come. I have a doctor's appointment at 9:30.", nil},
		{"we pay 1200 and 300", "We will pay 300 and 1200.", nil},
		{finnish, "Hei, voisitko katsoa tätä pull requestia tänään? Siinä on 2 tiedostoa.", nil},
		{"thx", "Thank you.", nil},
		{"QA did not have enough time", "QA had insufficient time.", nil},
		{"I am 9 years old", "I am nine years old.", nil},
		// What the models really did.
		{"we wont pay 1200 until you fix it", "We will not pay $1200 until you correct it.", []string{"a currency sign changed"}},
		{"doctor at 9:30", "I have a doctor's appointment at 9:30 AM.", []string{"AM or PM changed"}},
		{"there are still 3 bugs open", "There are open bugs.", []string{"a number changed"}},
		{"I can come on Monday", "I cannot come on Monday.", []string{`a "not" was added or removed`}},
		{finnish, "Hello, could you possibly look at my pull request today when you have a chance? It has two files.", []string{"the language may have changed"}},
		{"could you look at this when you have a chance", "Könnten Sie sich das ansehen, wenn Sie Zeit haben?", []string{"the language may have changed"}},
	} {
		if got := Warnings(c.a, c.b); !slices.Equal(got, c.want) {
			t.Errorf("Warnings(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

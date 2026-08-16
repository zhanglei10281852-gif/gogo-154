package money

import "testing"

func TestStringAndParse(t *testing.T) {
	for _, want := range []struct {
		cents Cents
		text  string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{20, "0.20"},
		{200, "2.00"},
		{1234, "12.34"},
		{-1234, "-12.34"},
		{100000, "1000.00"},
	} {
		if got := want.cents.String(); got != want.text {
			t.Fatalf("%d cents prints as %q, want %q", want.cents, got, want.text)
		}
	}
	for _, want := range []struct {
		text  string
		cents Cents
	}{
		{"0", 0}, {"2", 200}, {"2.5", 250}, {"2.50", 250}, {"12.34", 1234},
		{" 12.34 ", 1234}, {"-3.05", -305}, {".75", 75},
	} {
		got, err := Parse(want.text)
		if err != nil {
			t.Fatalf("Parse(%q): %v", want.text, err)
		}
		if got != want.cents {
			t.Fatalf("Parse(%q) is %d, want %d", want.text, got, want.cents)
		}
	}
	for _, bad := range []string{"", "  ", "abc", "1.234", "1.2.3", "--1"} {
		if got, err := Parse(bad); err == nil {
			t.Fatalf("Parse(%q) should fail, gave %d", bad, got)
		}
	}
}

func TestPercentRoundsHalfUp(t *testing.T) {
	for _, want := range []struct {
		amount  Cents
		percent int
		out     Cents
	}{
		{400, 100, 400},
		{400, 80, 320},
		{400, 50, 200},
		{405, 50, 203},
		{403, 50, 202},
		{401, 50, 201},
		{0, 50, 0},
		{-400, 50, -200},
		{-405, 50, -203},
	} {
		if got := want.amount.Percent(want.percent); got != want.out {
			t.Fatalf("%s at %d%% is %s, want %s",
				want.amount, want.percent, got, want.out)
		}
	}
}

func TestShareRoundsDown(t *testing.T) {
	if got := Share(500, 1, 3); got != 166 {
		t.Fatalf("a third of 5.00 is %s, want 1.66", got)
	}
	if got := Share(500, 0, 3); got != 0 {
		t.Fatalf("no weight takes %s", got)
	}
	if got := Share(500, 3, 0); got != 0 {
		t.Fatalf("no total gives %s", got)
	}
	// Three equal shares of 5.00 leave two cents for the caller to hand out.
	handed := Share(500, 1, 3) * 3
	if 500-handed != 2 {
		t.Fatalf("three thirds of 5.00 leave %s", 500-handed)
	}
}

func TestSum(t *testing.T) {
	if got := Sum([]Cents{100, 250, -50}); got != 300 {
		t.Fatalf("the sum is %s, want 3.00", got)
	}
	if got := Sum(nil); got != Zero {
		t.Fatalf("an empty sum is %s", got)
	}
}

package discount

import (
	"strings"
	"testing"

	"farecut/internal/money"
)

func TestRateClimbsTheLadder(t *testing.T) {
	for _, want := range []struct {
		spent   money.Cents
		percent int
		step    int
	}{
		{0, 100, 1},
		{100, 100, 1},
		{1499, 100, 1},
		{1500, 80, 2},
		{2000, 80, 2},
		{2399, 80, 2},
		{2400, 50, 3},
		{9999, 50, 3},
	} {
		if got := Rate(want.spent); got != want.percent {
			t.Fatalf("after %s the rate is %d%%, want %d%%", want.spent, got, want.percent)
		}
		if got := Step(want.spent); got != want.step {
			t.Fatalf("after %s the step is %d, want %d", want.spent, got, want.step)
		}
	}
}

func TestLadderIsTheCallersCopy(t *testing.T) {
	ladder := Ladder()
	if len(ladder) != 3 {
		t.Fatalf("the ladder has %d steps", len(ladder))
	}
	if ladder[0].AfterCents != 0 || ladder[0].Percent != 100 {
		t.Fatalf("the first step is %+v", ladder[0])
	}
	for i := 1; i < len(ladder); i++ {
		if ladder[i].AfterCents <= ladder[i-1].AfterCents {
			t.Fatalf("step %d starts at %s and step %d at %s",
				i, ladder[i-1].AfterCents, i+1, ladder[i].AfterCents)
		}
		if ladder[i].Percent >= ladder[i-1].Percent {
			t.Fatalf("step %d pays %d%% and step %d pays %d%%",
				i, ladder[i-1].Percent, i+1, ladder[i].Percent)
		}
	}
	ladder[0].Percent = 1
	if Ladder()[0].Percent == 1 {
		t.Fatalf("writing into the ladder changed the poster")
	}
}

func TestTransferRebate(t *testing.T) {
	for _, want := range []struct {
		operators int
		rebate    money.Cents
	}{
		{0, 0}, {1, 0}, {2, 50}, {3, 100}, {4, 100}, {9, 100},
	} {
		if got := Transfer(want.operators); got != want.rebate {
			t.Fatalf("%d operators rebate %s, want %s", want.operators, got, want.rebate)
		}
	}
}

func TestChargeOnTheFirstStep(t *testing.T) {
	day := NewDay()
	charge := day.Charge("C-1", 400, 1)
	if charge.Full != 400 || charge.Rebate != 0 || charge.Percent != 100 || charge.Charged != 400 {
		t.Fatalf("the first journey is %s", charge)
	}
	if charge.SpentBefore != 0 || charge.SpentAfter != 400 {
		t.Fatalf("the first journey moved the day from %s to %s", charge.SpentBefore, charge.SpentAfter)
	}
	if day.Spent("C-1") != 400 || day.Journeys("C-1") != 1 {
		t.Fatalf("the card has spent %s over %d journeys", day.Spent("C-1"), day.Journeys("C-1"))
	}
}

func TestTheRebateComesOffBeforeTheRate(t *testing.T) {
	day := NewDay()
	charge := day.Charge("C-9", 500, 3)
	if charge.Full != 500 || charge.Rebate != 100 || charge.Rated != 400 {
		t.Fatalf("a journey across three operators is %s", charge)
	}
	if charge.Percent != 100 || charge.Charged != 400 {
		t.Fatalf("a journey across three operators is charged %s at %d%%", charge.Charged, charge.Percent)
	}
	// A rebate can never take a fare below nothing.
	small := NewDay().Charge("C-9", 50, 4)
	if small.Rebate != 100 || small.Rated != 0 || small.Charged != 0 {
		t.Fatalf("a rebate larger than the fare gives %s", small)
	}
}

func TestTheDayAddsUpWhileTheRateIsFull(t *testing.T) {
	day := NewDay()
	running := money.Zero
	for i := 0; i < 3; i++ {
		charge := day.Charge("C-2", 400, 1)
		if charge.Percent != 100 || charge.Charged != 400 {
			t.Fatalf("journey %d is %s", i+1, charge)
		}
		if charge.SpentBefore != running {
			t.Fatalf("journey %d started from %s, want %s", i+1, charge.SpentBefore, running)
		}
		running += charge.Charged
		if charge.SpentAfter != running {
			t.Fatalf("journey %d ended at %s, want %s", i+1, charge.SpentAfter, running)
		}
	}
	if day.Spent("C-2") != 1200 || day.Journeys("C-2") != 3 {
		t.Fatalf("the card has spent %s over %d journeys", day.Spent("C-2"), day.Journeys("C-2"))
	}
}

func TestCardsAndTotal(t *testing.T) {
	day := NewDay()
	day.Charge("C-30", 200, 1)
	day.Charge("C-10", 300, 1)
	day.Charge("C-20", 400, 1)
	if got := strings.Join(day.Cards(), ","); got != "C-10,C-20,C-30" {
		t.Fatalf("the cards used today are %q", got)
	}
	if day.Total() != 900 {
		t.Fatalf("the day comes to %s", day.Total())
	}
	if day.Spent("C-99") != 0 || day.Journeys("C-99") != 0 {
		t.Fatalf("an unused card has spent %s", day.Spent("C-99"))
	}
}

func TestRenderReadsAsAPoster(t *testing.T) {
	drawn := Render()
	for _, want := range []string{"step", "15.00", "24.00", "80%", "50%", "0.50", "1.00"} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("the poster says nothing about %q:\n%s", want, drawn)
		}
	}
}

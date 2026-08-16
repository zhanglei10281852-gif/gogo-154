// Package discount works out what a passenger is actually charged for a journey.
//
// Two things come off the full fare. A journey carried by more than one operator
// gets a transfer rebate, because the passenger should not pay an entry fare twice
// for one trip. And a passenger who has already spent enough today pays a
// percentage of the fare instead of all of it, which is how a city puts a soft cap
// on a heavy day. The ladder is climbed on what the passenger has actually been
// charged today, not on what the journeys would have cost undiscounted, because
// the amount on the ladder is the amount taken off the card.
package discount

import (
	"fmt"
	"sort"
	"strings"

	"farecut/internal/money"
)

// Tier is one step of the daily ladder: once a passenger has been charged
// AfterCents today, everything after that is charged at Percent of the fare.
type Tier struct {
	AfterCents money.Cents
	Percent    int
}

// tiers is the ladder in force, in the order it is climbed.
var tiers = []Tier{
	{AfterCents: 0, Percent: 100},
	{AfterCents: 1500, Percent: 80},
	{AfterCents: 2400, Percent: 50},
}

// TransferCents is the rebate for every operator after the first one that carries
// a passenger on a single journey.
const TransferCents = money.Cents(50)

// TransferMax is the most a single journey can be rebated for transfers.
const TransferMax = money.Cents(100)

// Ladder lists the daily ladder.
func Ladder() []Tier {
	out := make([]Tier, len(tiers))
	copy(out, tiers)
	return out
}

// Rate is the percentage of the fare a passenger pays once they have been charged
// this much today.
func Rate(spent money.Cents) int {
	percent := tiers[0].Percent
	for _, tier := range tiers {
		if spent >= tier.AfterCents {
			percent = tier.Percent
		}
	}
	return percent
}

// Step reports which rung of the ladder a passenger is on, counting from one.
func Step(spent money.Cents) int {
	step := 1
	for i, tier := range tiers {
		if spent >= tier.AfterCents {
			step = i + 1
		}
	}
	return step
}

// Transfer is the rebate for a journey carried by this many operators.
func Transfer(operators int) money.Cents {
	if operators < 2 {
		return money.Zero
	}
	rebate := money.Cents(operators-1) * TransferCents
	if rebate > TransferMax {
		return TransferMax
	}
	return rebate
}

// Charge is what one journey costs the passenger and how the figure was reached.
type Charge struct {
	Full        money.Cents
	Rebate      money.Cents
	Rated       money.Cents
	Percent     int
	Charged     money.Cents
	SpentBefore money.Cents
	SpentAfter  money.Cents
}

// String prints a charge the way a statement line does.
func (c Charge) String() string {
	return fmt.Sprintf("full %s rebate %s at %d%% charged %s (spent %s to %s)",
		c.Full, c.Rebate, c.Percent, c.Charged, c.SpentBefore, c.SpentAfter)
}

// Day is what every card has been charged so far today.
type Day struct {
	spent map[string]money.Cents
	count map[string]int
}

// NewDay starts a fresh day.
func NewDay() *Day {
	return &Day{spent: make(map[string]money.Cents), count: make(map[string]int)}
}

// Spent is what a card has been charged today.
func (d *Day) Spent(card string) money.Cents { return d.spent[card] }

// Journeys is how many journeys a card has made today.
func (d *Day) Journeys(card string) int { return d.count[card] }

// Cards lists the cards used today, in card order.
func (d *Day) Cards() []string {
	out := make([]string, 0, len(d.spent))
	for card := range d.spent {
		out = append(out, card)
	}
	sort.Strings(out)
	return out
}

// Total is what every card together has been charged today.
func (d *Day) Total() money.Cents {
	total := money.Zero
	for _, amount := range d.spent {
		total += amount
	}
	return total
}

// Charge prices one journey for a card and adds it to the card's day.
func (d *Day) Charge(card string, full money.Cents, operators int) Charge {
	before := d.spent[card]
	rebate := Transfer(operators)
	rated := full - rebate
	if rated < 0 {
		rated = money.Zero
	}
	percent := Rate(before)
	charged := rated.Percent(percent)
	d.spent[card] += charged
	d.count[card]++
	return Charge{
		Full:        full,
		Rebate:      rebate,
		Rated:       rated,
		Percent:     percent,
		Charged:     charged,
		SpentBefore: before,
		SpentAfter:  d.spent[card],
	}
}

// Render prints the ladder the way the fare poster does.
func Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-5s %-24s %s\n", "step", "once charged today", "pays")
	for i, tier := range tiers {
		fmt.Fprintf(&b, "%-5d %-24s %d%%\n", i+1, tier.AfterCents.String(), tier.Percent)
	}
	fmt.Fprintf(&b, "transfer rebate %s per operator after the first, at most %s\n",
		TransferCents, TransferMax)
	return b.String()
}

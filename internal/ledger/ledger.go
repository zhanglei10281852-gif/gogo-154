// Package ledger keeps the day's books.
//
// Every journey that is priced goes in, with what the passenger was charged and
// how that amount was split between the operators. Two sums have to come out
// right at the end of the day, and the whole point of keeping the books this way
// is to be able to check them: what the operators were credited has to equal what
// the passengers were charged, and what each card was charged has to equal what
// the day's discount ladder says that card has spent.
package ledger

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"farecut/internal/clearing"
	"farecut/internal/discount"
	"farecut/internal/journey"
	"farecut/internal/money"
	"farecut/internal/network"
	"farecut/internal/tariff"
)

// Record is one journey as it stands in the books.
type Record struct {
	Seq       int
	Card      string
	From      string
	To        string
	In        time.Time
	Out       time.Time
	Minutes   int
	Metres    int
	Transfers int
	Flags     []string
	Charge    discount.Charge
	Shares    []clearing.Share
}

// Book is the day's books.
type Book struct {
	net     *network.Network
	scheme  *clearing.Scheme
	day     *discount.Day
	records []Record
}

// New opens a fresh set of books.
func New(net *network.Network, scheme *clearing.Scheme) *Book {
	return &Book{net: net, scheme: scheme, day: discount.NewDay()}
}

// Day is the discount ladder for the day these books cover.
func (b *Book) Day() *discount.Day { return b.day }

// Post prices a journey against the day and writes it into the books.
func (b *Book) Post(trip journey.Journey) (Record, error) {
	entry := trip.EntryOperator()
	if entry == "" {
		entry = b.net.OperatorAt(trip.From)
	}
	if entry == "" {
		return Record{}, fmt.Errorf("no operator runs the gates at %s", trip.From)
	}
	charge := b.day.Charge(trip.Card, trip.Full, len(trip.Operators()))
	shares, err := b.scheme.Split(charge.Charged, tariff.GateCents, entry, trip.Legs)
	if err != nil {
		return Record{}, err
	}
	record := Record{
		Seq:       len(b.records) + 1,
		Card:      trip.Card,
		From:      trip.From,
		To:        trip.To,
		In:        trip.In,
		Out:       trip.Out,
		Minutes:   trip.Minutes(),
		Metres:    trip.Metres,
		Transfers: len(trip.Legs) - 1,
		Flags:     trip.Flags,
		Charge:    charge,
		Shares:    shares,
	}
	if record.Transfers < 0 {
		record.Transfers = 0
	}
	b.records = append(b.records, record)
	return record, nil
}

// Records lists the journeys in the books, in the order they were posted.
func (b *Book) Records() []Record {
	out := make([]Record, len(b.records))
	copy(out, b.records)
	return out
}

// Count is how many journeys are in the books.
func (b *Book) Count() int { return len(b.records) }

// Charged is what the passengers were charged altogether.
func (b *Book) Charged() money.Cents {
	total := money.Zero
	for _, record := range b.records {
		total += record.Charge.Charged
	}
	return total
}

// OperatorTotal is one operator's credit for the day.
type OperatorTotal struct {
	Operator string
	Name     string
	Account  string
	Member   bool
	Journeys int
	Metres   int
	Gate     money.Cents
	Amount   money.Cents
}

// Total is the whole credit.
func (t OperatorTotal) Total() money.Cents { return t.Gate + t.Amount }

// Clearing adds the day's splits up by operator, in operator code order.
func (b *Book) Clearing() []OperatorTotal {
	held := make(map[string]*OperatorTotal)
	var codes []string
	for _, record := range b.records {
		for _, share := range record.Shares {
			total, known := held[share.Operator]
			if !known {
				total = &OperatorTotal{
					Operator: share.Operator, Name: share.Name,
					Account: share.Account, Member: share.Member,
				}
				held[share.Operator] = total
				codes = append(codes, share.Operator)
			}
			total.Journeys++
			total.Metres += share.Metres
			total.Gate += share.Gate
			total.Amount += share.Amount
		}
	}
	sort.Strings(codes)
	out := make([]OperatorTotal, 0, len(codes))
	for _, code := range codes {
		out = append(out, *held[code])
	}
	return out
}

// CardTotal is what one card was charged for the day, from both sides.
type CardTotal struct {
	Card     string
	Journeys int
	Charged  money.Cents
	Spent    money.Cents
	Agrees   bool
}

// Cards adds the day's journeys up by card, in card order, and checks each card
// against the discount ladder.
func (b *Book) Cards() []CardTotal {
	charged := make(map[string]money.Cents)
	count := make(map[string]int)
	for _, record := range b.records {
		charged[record.Card] += record.Charge.Charged
		count[record.Card]++
	}
	cards := b.day.Cards()
	out := make([]CardTotal, 0, len(cards))
	for _, card := range cards {
		total := CardTotal{
			Card: card, Journeys: count[card],
			Charged: charged[card], Spent: b.day.Spent(card),
		}
		total.Agrees = total.Charged == total.Spent
		out = append(out, total)
	}
	return out
}

// Reconciliation is the day-end check on the books.
type Reconciliation struct {
	Journeys    int
	Charged     money.Cents
	Distributed money.Cents
	Difference  money.Cents
	Balanced    bool
	CardsAgree  bool
	Operators   []OperatorTotal
	Cards       []CardTotal
}

// Reconcile checks the day's books.
func (b *Book) Reconcile() Reconciliation {
	out := Reconciliation{
		Journeys:  len(b.records),
		Charged:   b.Charged(),
		Operators: b.Clearing(),
		Cards:     b.Cards(),
	}
	for _, total := range out.Operators {
		out.Distributed += total.Total()
	}
	out.Difference = out.Charged - out.Distributed
	out.Balanced = out.Difference == 0
	out.CardsAgree = true
	for _, card := range out.Cards {
		if !card.Agrees {
			out.CardsAgree = false
		}
	}
	return out
}

// Render prints the day-end check.
func Render(r Reconciliation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d journeys, charged %s, distributed %s, difference %s\n",
		r.Journeys, r.Charged, r.Distributed, r.Difference)
	fmt.Fprintf(&b, "%-5s %-28s %8s %8s %8s %8s\n",
		"code", "operator", "trips", "metres", "gate", "amount")
	for _, total := range r.Operators {
		fmt.Fprintf(&b, "%-5s %-28s %8d %8d %8s %8s\n",
			total.Operator, total.Name, total.Journeys, total.Metres, total.Gate, total.Amount)
	}
	for _, card := range r.Cards {
		mark := "ok"
		if !card.Agrees {
			mark = "does not agree with the ladder"
		}
		fmt.Fprintf(&b, "card %-10s %2d trips charged %8s ladder %8s  %s\n",
			card.Card, card.Journeys, card.Charged, card.Spent, mark)
	}
	verdict := "the books balance"
	if !r.Balanced || !r.CardsAgree {
		verdict = "the books do not balance"
	}
	fmt.Fprintf(&b, "%s\n", verdict)
	return b.String()
}

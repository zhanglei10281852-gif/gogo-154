package ledger

import (
	"strings"
	"testing"
	"time"

	"farecut/internal/clearing"
	"farecut/internal/journey"
	"farecut/internal/network"
)

func at(clock string) time.Time {
	parsed, err := time.Parse(time.RFC3339, "2026-08-17T"+clock+":00Z")
	if err != nil {
		panic(err)
	}
	return parsed
}

func books(t *testing.T) (*network.Network, *journey.Register, *Book) {
	t.Helper()
	net := network.City()
	scheme := clearing.NewScheme(
		clearing.Party{Code: "MTC", Name: "Meridian Transit Company", Account: "MTC-0001"},
		clearing.Party{Code: "NRL", Name: "Northrail", Account: "NRL-0044"},
		clearing.Party{Code: "HSL", Name: "Harbour and Southern Lines", Account: "HSL-0107"},
	)
	return net, journey.NewRegister(net), New(net, scheme)
}

func ride(t *testing.T, r *journey.Register, book *Book, card, from, to, in, out string) Record {
	t.Helper()
	if err := r.TapIn(journey.Tap{Card: card, Station: from, Kind: journey.In, At: at(in)}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	trip, err := r.TapOut(journey.Tap{Card: card, Station: to, Kind: journey.Out, At: at(out)})
	if err != nil {
		t.Fatalf("TapOut: %v", err)
	}
	record, err := book.Post(trip)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	return record
}

func TestPostingOneJourney(t *testing.T) {
	_, r, book := books(t)
	record := ride(t, r, book, "C-1", "WGT", "LKS", "07:42", "08:19")
	if record.Seq != 1 || record.Card != "C-1" {
		t.Fatalf("the record is %+v", record)
	}
	if record.From != "WGT" || record.To != "LKS" || record.Metres != 13900 {
		t.Fatalf("the record is %s to %s over %d m", record.From, record.To, record.Metres)
	}
	if record.Transfers != 1 || record.Minutes != 37 {
		t.Fatalf("the record has %d transfers over %d minutes", record.Transfers, record.Minutes)
	}
	if record.Charge.Full != 400 || record.Charge.Charged != 400 || record.Charge.Percent != 100 {
		t.Fatalf("the charge is %s", record.Charge)
	}
	if len(record.Shares) != 1 || record.Shares[0].Operator != "MTC" {
		t.Fatalf("the split is %+v", record.Shares)
	}
	if clearing.Total(record.Shares) != record.Charge.Charged {
		t.Fatalf("the split comes to %s and the passenger paid %s",
			clearing.Total(record.Shares), record.Charge.Charged)
	}
	if book.Count() != 1 || book.Charged() != 400 {
		t.Fatalf("the books hold %d journeys worth %s", book.Count(), book.Charged())
	}
}

func TestAJourneyThatGoesNowhereStillClears(t *testing.T) {
	_, r, book := books(t)
	record := ride(t, r, book, "C-2", "MUS", "MUS", "10:00", "10:12")
	if record.Metres != 0 || record.Transfers != 0 {
		t.Fatalf("the record is %d m over %d transfers", record.Metres, record.Transfers)
	}
	if len(record.Shares) != 1 {
		t.Fatalf("the split is %+v", record.Shares)
	}
	// MUS is on line 2 only, so the gates there belong to the operator of line 2.
	if record.Shares[0].Operator != "MTC" || clearing.Total(record.Shares) != 200 {
		t.Fatalf("the split is %+v", record.Shares)
	}
	if !record.Shares[0].Member {
		t.Fatalf("the share is not credited to a party: %+v", record.Shares[0])
	}
}

func TestClearingAddsUpByOperator(t *testing.T) {
	_, r, book := books(t)
	ride(t, r, book, "C-1", "WGT", "LKS", "07:42", "08:19")
	ride(t, r, book, "C-1", "LKS", "WGT", "17:58", "18:36")
	ride(t, r, book, "C-3", "WGT", "CEN", "09:00", "09:20")
	totals := book.Clearing()
	if len(totals) != 1 || totals[0].Operator != "MTC" {
		t.Fatalf("the day clears to %+v", totals)
	}
	if totals[0].Journeys != 3 {
		t.Fatalf("MTC carried %d journeys", totals[0].Journeys)
	}
	if totals[0].Gate != 60 {
		t.Fatalf("MTC kept %s in gate fees", totals[0].Gate)
	}
	if totals[0].Total() != book.Charged() {
		t.Fatalf("MTC was credited %s and the passengers paid %s",
			totals[0].Total(), book.Charged())
	}
}

func TestCardsAgreeWithTheLadder(t *testing.T) {
	_, r, book := books(t)
	ride(t, r, book, "C-1", "WGT", "LKS", "07:42", "08:19")
	ride(t, r, book, "C-1", "LKS", "WGT", "17:58", "18:36")
	ride(t, r, book, "C-3", "WGT", "CEN", "09:00", "09:20")
	cards := book.Cards()
	if len(cards) != 2 || cards[0].Card != "C-1" || cards[1].Card != "C-3" {
		t.Fatalf("the cards are %+v", cards)
	}
	if cards[0].Journeys != 2 || cards[0].Charged != 800 {
		t.Fatalf("C-1 made %d journeys worth %s", cards[0].Journeys, cards[0].Charged)
	}
	for _, card := range cards {
		if !card.Agrees {
			t.Fatalf("card %s was charged %s and the ladder says %s",
				card.Card, card.Charged, card.Spent)
		}
	}
}

func TestReconcileBalances(t *testing.T) {
	_, r, book := books(t)
	ride(t, r, book, "C-1", "WGT", "LKS", "07:42", "08:19")
	ride(t, r, book, "C-1", "LKS", "WGT", "17:58", "18:36")
	ride(t, r, book, "C-2", "MUS", "MUS", "10:00", "10:12")
	ride(t, r, book, "C-3", "WGT", "OAK", "11:00", "11:40")
	report := book.Reconcile()
	if report.Journeys != 4 {
		t.Fatalf("the day has %d journeys", report.Journeys)
	}
	if report.Charged != report.Distributed || report.Difference != 0 || !report.Balanced {
		t.Fatalf("the day charged %s and distributed %s", report.Charged, report.Distributed)
	}
	if !report.CardsAgree {
		t.Fatalf("the cards do not agree with the ladder: %+v", report.Cards)
	}
	drawn := Render(report)
	for _, want := range []string{"4 journeys", "difference 0.00", "MTC", "the books balance"} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, drawn)
		}
	}
}

func TestRecordsAreTheCallersCopy(t *testing.T) {
	_, r, book := books(t)
	ride(t, r, book, "C-1", "WGT", "LKS", "07:42", "08:19")
	records := book.Records()
	records[0].Card = "CHANGED"
	if book.Records()[0].Card == "CHANGED" {
		t.Fatalf("writing into the list changed the books")
	}
	if book.Records()[0].Seq != 1 {
		t.Fatalf("the first record is numbered %d", book.Records()[0].Seq)
	}
}

func TestAnEmptyDayBalances(t *testing.T) {
	_, _, book := books(t)
	report := book.Reconcile()
	if !report.Balanced || !report.CardsAgree || report.Journeys != 0 {
		t.Fatalf("an empty day reads %+v", report)
	}
	if len(report.Operators) != 0 || len(report.Cards) != 0 {
		t.Fatalf("an empty day has %d operators and %d cards",
			len(report.Operators), len(report.Cards))
	}
}

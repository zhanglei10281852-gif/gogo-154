package journey

import (
	"errors"
	"strings"
	"testing"
	"time"

	"farecut/internal/network"
)

func at(clock string) time.Time {
	parsed, err := time.Parse(time.RFC3339, "2026-08-17T"+clock+":00Z")
	if err != nil {
		panic(err)
	}
	return parsed
}

func register(t *testing.T) *Register {
	t.Helper()
	return NewRegister(network.City())
}

func TestAPlainJourney(t *testing.T) {
	r := register(t)
	if err := r.TapIn(Tap{Card: "C-1", Station: "WGT", Kind: In, At: at("07:42")}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	if r.OpenCount() != 1 {
		t.Fatalf("%d cards are inside the gates", r.OpenCount())
	}
	if held, inside := r.Open("C-1"); !inside || held.Station != "WGT" {
		t.Fatalf("C-1 is inside at %q", held.Station)
	}
	trip, err := r.TapOut(Tap{Card: "C-1", Station: "LKS", Kind: Out, At: at("08:19")})
	if err != nil {
		t.Fatalf("TapOut: %v", err)
	}
	if trip.From != "WGT" || trip.To != "LKS" {
		t.Fatalf("the journey is %s to %s", trip.From, trip.To)
	}
	if trip.Metres != 13900 || trip.Minutes() != 37 {
		t.Fatalf("the journey is %d m and %d minutes", trip.Metres, trip.Minutes())
	}
	if trip.Full != 400 {
		t.Fatalf("the journey costs %s, want 4.00", trip.Full)
	}
	if len(trip.Legs) != 2 || len(trip.Flags) != 0 {
		t.Fatalf("the journey has %d legs and flags %v", len(trip.Legs), trip.Flags)
	}
	if trip.EntryOperator() != "MTC" {
		t.Fatalf("the entry gates are %q", trip.EntryOperator())
	}
	if got := strings.Join(trip.Operators(), ","); got != "MTC" {
		t.Fatalf("the journey is carried by %q", got)
	}
	if r.OpenCount() != 0 {
		t.Fatalf("%d cards are still inside the gates", r.OpenCount())
	}
}

func TestAJourneyAcrossOperators(t *testing.T) {
	r := register(t)
	if err := r.TapIn(Tap{Card: "C-2", Station: "WGT", At: at("09:05")}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	trip, err := r.TapOut(Tap{Card: "C-2", Station: "FER", At: at("09:58")})
	if err != nil {
		t.Fatalf("TapOut: %v", err)
	}
	if trip.Metres != 19100 || trip.Full != 500 {
		t.Fatalf("the journey is %d m at %s", trip.Metres, trip.Full)
	}
	if got := strings.Join(trip.Operators(), ","); got != "MTC,NRL,HSL" {
		t.Fatalf("the journey is carried by %q", got)
	}
	if trip.EntryOperator() != "MTC" {
		t.Fatalf("the entry gates are %q", trip.EntryOperator())
	}
}

func TestSameStationAndOverstay(t *testing.T) {
	r := register(t)
	if err := r.TapIn(Tap{Card: "C-3", Station: "MUS", At: at("10:00")}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	trip, err := r.TapOut(Tap{Card: "C-3", Station: "MUS", At: at("10:12")})
	if err != nil {
		t.Fatalf("TapOut: %v", err)
	}
	if !trip.Has(SameStation) || trip.Has(Overstay) {
		t.Fatalf("the flags are %v", trip.Flags)
	}
	if trip.Full != 200 || trip.Metres != 0 {
		t.Fatalf("leaving the station you entered costs %s over %d m", trip.Full, trip.Metres)
	}

	if err := r.TapIn(Tap{Card: "C-4", Station: "MUS", At: at("10:00")}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	long, err := r.TapOut(Tap{Card: "C-4", Station: "MUS", At: at("11:30")})
	if err != nil {
		t.Fatalf("TapOut: %v", err)
	}
	if !long.Has(SameStation) || !long.Has(Overstay) || long.Full != 900 {
		t.Fatalf("an hour and a half inside the gates costs %s with flags %v", long.Full, long.Flags)
	}

	if err := r.TapIn(Tap{Card: "C-5", Station: "WGT", At: at("08:00")}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	slow, err := r.TapOut(Tap{Card: "C-5", Station: "OAK", At: at("13:04")})
	if err != nil {
		t.Fatalf("TapOut: %v", err)
	}
	if !slow.Has(Overstay) || slow.Full != 900 {
		t.Fatalf("five hours costs %s with flags %v", slow.Full, slow.Flags)
	}
}

func TestTapsThatAreRefused(t *testing.T) {
	r := register(t)
	for _, want := range []struct {
		code string
		tap  Tap
	}{
		{NoCard, Tap{Station: "WGT", Kind: In, At: at("08:00")}},
		{UnknownKind, Tap{Card: "C-9", Station: "WGT", Kind: "sideways", At: at("08:00")}},
		{UnknownStation, Tap{Card: "C-9", Station: "ZZZ", Kind: In, At: at("08:00")}},
		{UnknownKind, Tap{Card: "C-9", Station: "WGT", Kind: In}},
	} {
		err := r.TapIn(want.tap)
		if err == nil {
			t.Fatalf("%+v should be refused", want.tap)
		}
		var problem *Error
		if !errors.As(err, &problem) {
			t.Fatalf("%+v gave a %T", want.tap, err)
		}
		if problem.Code != want.code {
			t.Fatalf("%+v gave %q, want %q", want.tap, problem.Code, want.code)
		}
	}
	if r.OpenCount() != 0 {
		t.Fatalf("a refused tap left %d cards inside the gates", r.OpenCount())
	}
}

func TestTappingInTwice(t *testing.T) {
	r := register(t)
	if err := r.TapIn(Tap{Card: "C-6", Station: "WGT", At: at("08:00")}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	err := r.TapIn(Tap{Card: "C-6", Station: "CEN", At: at("08:20")})
	var problem *Error
	if !errors.As(err, &problem) || problem.Code != AlreadyIn {
		t.Fatalf("tapping in twice gave %v", err)
	}
	if !strings.Contains(problem.Message, "WGT") {
		t.Fatalf("the refusal says nothing about where the card went in: %q", problem.Message)
	}
	if held, _ := r.Open("C-6"); held.Station != "WGT" {
		t.Fatalf("the refused tap moved the card to %q", held.Station)
	}
}

func TestLeavingWithNoRecordOfEntering(t *testing.T) {
	r := register(t)
	trip, err := r.TapOut(Tap{Card: "C-7", Station: "CEN", At: at("12:30")})
	var problem *Error
	if !errors.As(err, &problem) {
		t.Fatalf("a tap out with no tap in gave %v and journey %+v", err, trip)
	}
	if problem.Code != NoEntry {
		t.Fatalf("a tap out with no tap in gave %q", problem.Code)
	}
	if !strings.Contains(problem.Message, "C-7") || !strings.Contains(problem.Message, "CEN") {
		t.Fatalf("the refusal reads %q", problem.Message)
	}
}

func TestLeavingBeforeEntering(t *testing.T) {
	r := register(t)
	if err := r.TapIn(Tap{Card: "C-8", Station: "WGT", At: at("09:00")}); err != nil {
		t.Fatalf("TapIn: %v", err)
	}
	_, err := r.TapOut(Tap{Card: "C-8", Station: "CEN", At: at("08:00")})
	var problem *Error
	if !errors.As(err, &problem) || problem.Code != OutOfOrder {
		t.Fatalf("leaving before entering gave %v", err)
	}
	if r.OpenCount() != 0 {
		t.Fatalf("the card is still inside the gates")
	}
}

func TestInsideListsTheCardsInOrder(t *testing.T) {
	r := register(t)
	for _, card := range []string{"C-30", "C-10", "C-20"} {
		if err := r.TapIn(Tap{Card: card, Station: "CEN", At: at("08:00")}); err != nil {
			t.Fatalf("TapIn: %v", err)
		}
	}
	if got := strings.Join(r.Inside(), ","); got != "C-10,C-20,C-30" {
		t.Fatalf("the cards inside the gates are %q", got)
	}
}

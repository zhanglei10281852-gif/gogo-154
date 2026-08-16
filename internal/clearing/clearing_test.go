package clearing

import (
	"strings"
	"testing"

	"farecut/internal/money"
	"farecut/internal/network"
)

func scheme() *Scheme {
	return NewScheme(
		Party{Code: "MTC", Name: "Meridian Transit Company", Account: "MTC-0001"},
		Party{Code: "NRL", Name: "Northrail", Account: "NRL-0044"},
		Party{Code: "HSL", Name: "Harbour and Southern Lines", Account: "HSL-0107"},
	)
}

func TestSchemeMembership(t *testing.T) {
	s := scheme()
	if got := len(s.Parties()); got != 3 {
		t.Fatalf("the agreement has %d parties", got)
	}
	if s.Parties()[0].Code != "HSL" {
		t.Fatalf("the parties come out as %+v", s.Parties())
	}
	for _, code := range []string{"MTC", "NRL", "HSL"} {
		if !s.Member(code) {
			t.Fatalf("%s is a party to the agreement", code)
		}
		party := s.Of(code)
		if party == nil || party.Account == "" {
			t.Fatalf("%s has no account", code)
		}
	}
	if s.Member("APX") || s.Of("APX") != nil {
		t.Fatalf("APX is not a party to the agreement")
	}
	// The list handed out is the caller's own copy.
	parties := s.Parties()
	parties[0].Account = "CHANGED"
	if s.Of(parties[0].Code).Account == "CHANGED" {
		t.Fatalf("writing into the list changed the agreement")
	}
}

func TestSplitAlongOneOperator(t *testing.T) {
	s := scheme()
	legs := []network.Leg{{Line: "L1", Operator: "MTC", From: "WGT", To: "LKS", Metres: 13900}}
	shares, err := s.Split(400, 20, "MTC", legs)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(shares) != 1 {
		t.Fatalf("one operator gives %d shares", len(shares))
	}
	only := shares[0]
	if only.Operator != "MTC" || only.Gate != 20 || only.Amount != 380 || only.Total() != 400 {
		t.Fatalf("the share is %+v", only)
	}
	if !only.Member || only.Account != "MTC-0001" {
		t.Fatalf("the share is not credited to the account: %+v", only)
	}
	if Total(shares) != 400 {
		t.Fatalf("the split comes to %s", Total(shares))
	}
}

func TestSplitByDistanceCarried(t *testing.T) {
	s := scheme()
	legs := []network.Leg{
		{Line: "L1", Operator: "MTC", From: "WGT", To: "ARC", Metres: 6800},
		{Line: "L3", Operator: "NRL", From: "ARC", To: "DKY", Metres: 2500},
		{Line: "L4", Operator: "HSL", From: "DKY", To: "FER", Metres: 9800},
	}
	shares, err := s.Split(400, 20, "MTC", legs)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(shares) != 3 {
		t.Fatalf("three operators give %d shares", len(shares))
	}
	if shares[0].Operator != "MTC" || shares[1].Operator != "NRL" || shares[2].Operator != "HSL" {
		t.Fatalf("the shares come out as %+v", shares)
	}
	if shares[0].Gate != 20 || shares[1].Gate != 0 || shares[2].Gate != 0 {
		t.Fatalf("the gate fee is spread over %+v", shares)
	}
	if shares[0].Metres != 6800 || shares[1].Metres != 2500 || shares[2].Metres != 9800 {
		t.Fatalf("the carried distances are %+v", shares)
	}
	// 3.80 shared over 19100 m: 1.35, 0.49 and 1.96, which adds back up.
	if shares[0].Amount != 135 || shares[1].Amount != 49 || shares[2].Amount != 196 {
		t.Fatalf("the amounts are %s, %s and %s",
			shares[0].Amount, shares[1].Amount, shares[2].Amount)
	}
	if Total(shares) != 400 {
		t.Fatalf("the split comes to %s, want 4.00", Total(shares))
	}
}

func TestTheRoundingRemainderGoesToTheLargestShare(t *testing.T) {
	s := scheme()
	// Three equal distances over 5.00 less the gate fee: 4.80 does not divide by
	// three, so the odd cents have to land somewhere and still add up.
	legs := []network.Leg{
		{Line: "L1", Operator: "MTC", Metres: 1000},
		{Line: "L3", Operator: "NRL", Metres: 1000},
		{Line: "L4", Operator: "HSL", Metres: 1001},
	}
	shares, err := s.Split(500, 20, "MTC", legs)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if Total(shares) != 500 {
		t.Fatalf("the split comes to %s, want 5.00", Total(shares))
	}
	biggest := shares[0]
	for _, share := range shares[1:] {
		if share.Amount > biggest.Amount {
			biggest = share
		}
	}
	if biggest.Operator != "HSL" {
		t.Fatalf("the largest share went to %s", biggest.Operator)
	}
	for total, want := range map[money.Cents]money.Cents{300: 300, 401: 401, 1000: 1000} {
		out, err := s.Split(total, 20, "MTC", legs)
		if err != nil {
			t.Fatalf("Split: %v", err)
		}
		if Total(out) != want {
			t.Fatalf("a fare of %s splits into %s", total, Total(out))
		}
	}
}

func TestSplitWithNoLegs(t *testing.T) {
	s := scheme()
	shares, err := s.Split(200, 20, "MTC", nil)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(shares) != 1 || shares[0].Operator != "MTC" {
		t.Fatalf("a journey that goes nowhere splits into %+v", shares)
	}
	if shares[0].Gate != 20 || shares[0].Amount != 180 || Total(shares) != 200 {
		t.Fatalf("the share is %+v", shares[0])
	}
}

func TestSplitRefusesNonsense(t *testing.T) {
	s := scheme()
	legs := []network.Leg{{Line: "L1", Operator: "MTC", Metres: 100}}
	if _, err := s.Split(-1, 20, "MTC", legs); err == nil {
		t.Fatalf("a negative fare should not clear")
	}
	if _, err := s.Split(200, 20, "", legs); err == nil {
		t.Fatalf("a fare with no entry operator should not clear")
	}
	if _, err := s.Split(200, 20, "MTC", []network.Leg{{Line: "L1", Metres: 100}}); err == nil {
		t.Fatalf("a leg with no operator should not clear")
	}
	if _, err := s.Split(200, 20, "MTC", []network.Leg{{Line: "L1", Operator: "MTC", Metres: -5}}); err == nil {
		t.Fatalf("a leg running backwards should not clear")
	}
	// A gate fee larger than the fare is capped at the fare, not taken twice.
	shares, err := s.Split(10, 20, "MTC", legs)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if shares[0].Gate != 10 || shares[0].Amount != 0 || Total(shares) != 10 {
		t.Fatalf("a fare smaller than the gate fee splits into %+v", shares[0])
	}
}

func TestRenderReadsAsASettlementAdvice(t *testing.T) {
	s := scheme()
	legs := []network.Leg{
		{Line: "L1", Operator: "MTC", Metres: 6800},
		{Line: "L4", Operator: "HSL", Metres: 9800},
	}
	shares, err := s.Split(400, 20, "MTC", legs)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	drawn := Render(shares)
	for _, want := range []string{"MTC", "HSL", "MTC-0001", "HSL-0107", "total 4.00"} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("the advice says nothing about %q:\n%s", want, drawn)
		}
	}
}

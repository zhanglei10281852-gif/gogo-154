package clearing

import (
	"testing"

	"farecut/internal/money"
	"farecut/internal/network"
)

func agreement() *Scheme {
	return NewScheme(
		Party{Code: "MTC", Name: "Meridian Transit Company", Account: "MTC-0001"},
		Party{Code: "NRL", Name: "Northrail", Account: "NRL-0044"},
		Party{Code: "HSL", Name: "Harbour and Southern Lines", Account: "HSL-0107"},
	)
}

// TestSplitWithAnOperatorOutsideTheAgreement covers a fare part of which was
// earned by an operator that does not settle through this scheme. A line run
// under concession bills the authority directly, so it is on the line map and it
// carries passengers, but there is no settlement account to credit. Its share
// still has to be worked out and listed, because the split is what the day's
// books are checked against and it has to add up to what the passenger paid.
func TestSplitWithAnOperatorOutsideTheAgreement(t *testing.T) {
	s := agreement()
	if s.Member("APX") || s.Of("APX") != nil {
		t.Fatalf("APX is not a party to this agreement")
	}

	legs := []network.Leg{
		{Line: "L1", Operator: "MTC", From: "WGT", To: "CEN", Metres: 5400},
		{Line: "AX", Operator: "APX", From: "CEN", To: "APT", Metres: 20500},
	}
	shares, err := s.Split(550, 20, "MTC", legs)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(shares) != 2 {
		t.Fatalf("two operators give %d shares", len(shares))
	}
	if shares[0].Operator != "MTC" || shares[1].Operator != "APX" {
		t.Fatalf("the shares come out as %+v", shares)
	}
	if !shares[0].Member || shares[0].Account != "MTC-0001" {
		t.Fatalf("the party's share is %+v", shares[0])
	}
	if shares[0].Gate != 20 || shares[0].Amount != 110 {
		t.Fatalf("the party's share is %s plus %s", shares[0].Gate, shares[0].Amount)
	}
	outside := shares[1]
	if outside.Member {
		t.Fatalf("the concession is not a party to the agreement: %+v", outside)
	}
	if outside.Account != "" {
		t.Fatalf("the concession has an account against it: %q", outside.Account)
	}
	if outside.Name != "Airport Express Concession" {
		t.Fatalf("the concession is listed as %q", outside.Name)
	}
	if outside.Metres != 20500 || outside.Gate != 0 || outside.Amount != 420 {
		t.Fatalf("the concession's share is %+v", outside)
	}
	if Total(shares) != 550 {
		t.Fatalf("the split comes to %s, want 5.50", Total(shares))
	}

	// A journey carried by nobody but the concession clears the same way, gate fee
	// and all.
	alone, err := s.Split(500, 20, "APX", []network.Leg{
		{Line: "AX", Operator: "APX", From: "CEN", To: "APT", Metres: 20500},
	})
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(alone) != 1 || alone[0].Operator != "APX" || alone[0].Member {
		t.Fatalf("a journey on the concession alone splits into %+v", alone)
	}
	if alone[0].Gate != 20 || alone[0].Amount != 480 || Total(alone) != 500 {
		t.Fatalf("the share is %+v", alone[0])
	}

	// The rounding remainder still lands somewhere and the split still adds up,
	// whichever side of the agreement the largest share is on.
	for _, paid := range []money.Cents{200, 301, 499, 550, 903} {
		out, err := s.Split(paid, 20, "MTC", legs)
		if err != nil {
			t.Fatalf("Split: %v", err)
		}
		if Total(out) != paid {
			t.Fatalf("a fare of %s splits into %s", paid, Total(out))
		}
	}

	// An agreement nobody is a party to yet still clears a fare; it just has no
	// account to credit.
	empty := NewScheme()
	bare, err := empty.Split(400, 20, "MTC", legs)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(bare) != 2 || Total(bare) != 400 {
		t.Fatalf("an empty agreement splits into %+v", bare)
	}
	for _, share := range bare {
		if share.Member || share.Account != "" {
			t.Fatalf("%s is credited under an empty agreement: %+v", share.Operator, share)
		}
	}
}

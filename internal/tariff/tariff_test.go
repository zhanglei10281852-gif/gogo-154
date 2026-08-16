package tariff

import (
	"strings"
	"testing"

	"farecut/internal/money"
)

func TestFareByDistance(t *testing.T) {
	for _, want := range []struct {
		metres int
		fare   money.Cents
	}{
		{0, 200},
		{1, 200},
		{3999, 200},
		{4001, 300},
		{8999, 300},
		{9001, 400},
		{13900, 400},
		{14001, 500},
		{19100, 500},
		{25900, 600},
		{30000, 700},
		{40000, 800},
		{50000, 900},
		{120000, 900},
	} {
		if got := Fare(want.metres); got != want.fare {
			t.Fatalf("%d m costs %s, want %s", want.metres, got, want.fare)
		}
	}
	if got := Fare(-5); got != Minimum() {
		t.Fatalf("a distance of -5 m costs %s", got)
	}
}

func TestBandNumbers(t *testing.T) {
	for _, want := range []struct {
		metres int
		band   int
		fare   money.Cents
	}{
		{1000, 1, 200},
		{5000, 2, 300},
		{13900, 3, 400},
		{19100, 4, 500},
		{25900, 5, 600},
		{99000, 8, 900},
	} {
		band, fare := Of(want.metres)
		if band != want.band || fare != want.fare {
			t.Fatalf("%d m is band %d at %s, want band %d at %s",
				want.metres, band, fare, want.band, want.fare)
		}
	}
}

func TestPosterIsConsistent(t *testing.T) {
	table := Table()
	if len(table) < 3 {
		t.Fatalf("the poster has %d bands", len(table))
	}
	if table[0].Fare != Minimum() {
		t.Fatalf("the first band is %s and the minimum is %s", table[0].Fare, Minimum())
	}
	if table[len(table)-1].Fare != Maximum() {
		t.Fatalf("the last band is %s and the maximum is %s",
			table[len(table)-1].Fare, Maximum())
	}
	if table[len(table)-1].UpToMetres != 0 {
		t.Fatalf("the last band closes at %d m", table[len(table)-1].UpToMetres)
	}
	for i := 1; i < len(table); i++ {
		if table[i].Fare <= table[i-1].Fare {
			t.Fatalf("band %d costs %s and band %d costs %s",
				i, table[i-1].Fare, i+1, table[i].Fare)
		}
	}
	for i := 1; i < len(table)-1; i++ {
		if table[i].UpToMetres <= table[i-1].UpToMetres {
			t.Fatalf("band %d closes at %d m and band %d closes at %d m",
				i, table[i-1].UpToMetres, i+1, table[i].UpToMetres)
		}
	}
	// The table handed out is the caller's own copy.
	table[0].Fare = 9999
	if Table()[0].Fare == 9999 {
		t.Fatalf("writing into the table changed the poster")
	}
	bounds := Boundaries()
	if len(bounds) != len(table)-1 {
		t.Fatalf("the poster has %d bands and %d boundaries", len(table), len(bounds))
	}
	if bounds[0] != 4000 {
		t.Fatalf("the first boundary is at %d m", bounds[0])
	}
}

func TestRenderReadsAsAPoster(t *testing.T) {
	drawn := Render()
	for _, want := range []string{"band", "up to 4000 m", "beyond the last band", "2.00", "9.00", "0.20"} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("the poster says nothing about %q:\n%s", want, drawn)
		}
	}
	if GateCents != 20 {
		t.Fatalf("the gate fee is %s", GateCents)
	}
}

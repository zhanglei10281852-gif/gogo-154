package network

import (
	"strings"
	"testing"
)

func TestCityBuilds(t *testing.T) {
	net := City()
	if got := len(net.Stations()); got != 23 {
		t.Fatalf("the network has %d stations, want 23", got)
	}
	if got := len(net.Lines()); got != 5 {
		t.Fatalf("the network has %d lines, want 5", got)
	}
	if got := strings.Join(net.Operators(), ","); got != "APX,HSL,MTC,NRL" {
		t.Fatalf("the operators are %q", got)
	}
	central, err := net.Station("cen")
	if err != nil {
		t.Fatalf("Station: %v", err)
	}
	if central.Name != "Central" {
		t.Fatalf("CEN is called %q", central.Name)
	}
	if got := strings.Join(central.Lines, ","); got != "AX,L1,L2" {
		t.Fatalf("CEN is on %q", got)
	}
	if _, err := net.Station("ZZZ"); err == nil {
		t.Fatalf("ZZZ is not a station")
	}
	if net.Known("ZZZ") || !net.Known("wgt") {
		t.Fatalf("Known does not read station codes the way Station does")
	}
	if got := net.OperatorAt("FER"); got != "HSL" {
		t.Fatalf("the gates at FER are run by %q", got)
	}
	if got := net.OperatorAt("CEN"); got != "APX" {
		t.Fatalf("the gates at CEN are run by %q", got)
	}
	if got := net.OperatorAt("ZZZ"); got != "" {
		t.Fatalf("the gates at ZZZ are run by %q", got)
	}
}

func TestNewRefusesABrokenLine(t *testing.T) {
	for _, bad := range []Line{
		{Code: "X1", Operator: "MTC", Stations: []string{"WGT"}, Metres: nil},
		{Code: "X2", Operator: "MTC", Stations: []string{"WGT", "KLN"}, Metres: []int{}},
		{Code: "X3", Operator: "MTC", Stations: []string{"WGT", "KLN"}, Metres: []int{0}},
		{Code: "X4", Operator: "MTC", Stations: []string{"WGT", "ZZZ"}, Metres: []int{100}},
	} {
		if _, err := New(bad); err == nil {
			t.Fatalf("line %s should not build", bad.Code)
		}
	}
	twice := Line{Code: "X5", Operator: "MTC", Stations: []string{"WGT", "KLN"}, Metres: []int{100}}
	if _, err := New(twice, twice); err == nil {
		t.Fatalf("the same line code should not build twice")
	}
}

func TestRouteAlongOneLine(t *testing.T) {
	net := City()
	path, err := net.Route("WGT", "CEN")
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if path.Metres != 5400 {
		t.Fatalf("WGT to CEN is %d m, want 5400", path.Metres)
	}
	if len(path.Legs) != 1 || path.Transfers() != 0 {
		t.Fatalf("WGT to CEN takes %d legs", len(path.Legs))
	}
	leg := path.Legs[0]
	if leg.Line != "L1" || leg.Operator != "MTC" || leg.From != "WGT" || leg.To != "CEN" || leg.Stops != 3 {
		t.Fatalf("the leg is %s", leg)
	}
	if !path.Continuous() {
		t.Fatalf("the route does not join up: %s", path.Describe())
	}
	if got := strings.Join(path.Operators(), ","); got != "MTC" {
		t.Fatalf("WGT to CEN is carried by %q", got)
	}
}

func TestRouteWithTransfers(t *testing.T) {
	net := City()
	path, err := net.Route("wgt", "fer")
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if path.Metres != 19100 || path.Transfers() != 2 {
		t.Fatalf("WGT to FER is %d m over %d transfers", path.Metres, path.Transfers())
	}
	want := []string{"L1 MTC WGT-ARC", "L3 NRL ARC-DKY", "L4 HSL DKY-FER"}
	for i, leg := range path.Legs {
		got := leg.Line + " " + leg.Operator + " " + leg.From + "-" + leg.To
		if got != want[i] {
			t.Fatalf("leg %d is %q, want %q", i+1, got, want[i])
		}
	}
	if !path.Continuous() {
		t.Fatalf("the route does not join up: %s", path.Describe())
	}
	if got := strings.Join(path.Operators(), ","); got != "MTC,NRL,HSL" {
		t.Fatalf("WGT to FER is carried by %q", got)
	}
	by := path.MetresBy()
	if by["MTC"] != 6800 || by["NRL"] != 2500 || by["HSL"] != 9800 {
		t.Fatalf("the carried distances are %v", by)
	}
	total := 0
	for _, metres := range by {
		total += metres
	}
	if total != path.Metres {
		t.Fatalf("the carried distances add up to %d, the route is %d", total, path.Metres)
	}
}

func TestRouteBothWaysAndErrors(t *testing.T) {
	net := City()
	out, err := net.Route("WGT", "LKS")
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	back, err := net.Route("LKS", "WGT")
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if out.Metres != back.Metres || out.Metres != 13900 {
		t.Fatalf("the two ways are %d m and %d m", out.Metres, back.Metres)
	}
	same, err := net.Route("CEN", "CEN")
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if same.Metres != 0 || len(same.Legs) != 0 || !same.Continuous() {
		t.Fatalf("CEN to CEN is %s", same.Describe())
	}
	for _, pair := range [][2]string{{"ZZZ", "CEN"}, {"CEN", "ZZZ"}, {"", "CEN"}} {
		if _, err := net.Route(pair[0], pair[1]); err == nil {
			t.Fatalf("%s to %s should not route", pair[0], pair[1])
		}
	}
}

func TestTheWalkingAllowanceKeepsTheRouteStraight(t *testing.T) {
	net := City()
	// OAK to NPK is one run along line 3. Line 1 and line 2 also join the two, but
	// only by going the long way round through Central.
	path, err := net.Route("OAK", "NPK")
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if len(path.Legs) != 1 || path.Legs[0].Line != "L3" || path.Metres != 5300 {
		t.Fatalf("OAK to NPK is %s", path.Describe())
	}
	if TransferMetres <= 0 {
		t.Fatalf("the walking allowance is %d m", TransferMetres)
	}
}

func TestDescribeReadsAsAnItinerary(t *testing.T) {
	net := City()
	path, err := net.Route("WGT", "FER")
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	described := path.Describe()
	for _, want := range []string{"WGT to FER", "19100 m", "2 transfers", "L1 MTC", "L3 NRL", "L4 HSL"} {
		if !strings.Contains(described, want) {
			t.Fatalf("the itinerary says nothing about %q:\n%s", want, described)
		}
	}
}

func TestContinuousSpotsABrokenRoute(t *testing.T) {
	good := Path{From: "A", To: "C", Legs: []Leg{
		{From: "A", To: "B"}, {From: "B", To: "C"},
	}}
	if !good.Continuous() {
		t.Fatalf("this route joins up")
	}
	for _, bad := range []Path{
		{From: "A", To: "C", Legs: []Leg{{From: "B", To: "C"}, {From: "A", To: "B"}}},
		{From: "A", To: "C", Legs: []Leg{{From: "A", To: "B"}}},
		{From: "A", To: "C", Legs: []Leg{{From: "B", To: "C"}}},
	} {
		if bad.Continuous() {
			t.Fatalf("this route does not join up: %v", bad.Legs)
		}
	}
	empty := Path{From: "A", To: "A"}
	if !empty.Continuous() {
		t.Fatalf("a journey that goes nowhere joins up")
	}
}

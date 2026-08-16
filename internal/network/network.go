// Package network holds the line map and works out how a passenger got from one
// station to another.
//
// A fare depends on the distance travelled, and the money has to be split
// between the operators that carried the passenger, so the system cannot simply
// measure the distance between two points: it has to decide which way the
// passenger went. The rule the industry uses is the shortest route a reasonable
// passenger would take, which is the shortest one by distance with a walking
// allowance charged for every change of line.
package network

import (
	"fmt"
	"sort"
	"strings"
)

// TransferMetres is the walking allowance charged against a change of line while
// the shortest route is worked out. It keeps the route from zigzagging between
// lines to save a few metres, and it is not part of the distance the passenger is
// charged for.
const TransferMetres = 600

// Line is one line of the network, in the order its stations are served.
type Line struct {
	Code     string
	Name     string
	Operator string
	Stations []string
	Metres   []int
}

// Station is one station of the network.
type Station struct {
	Code  string
	Name  string
	Lines []string
}

// Leg is one part of a route: the run along a single line, from the station the
// passenger joined it at to the station they left it at.
type Leg struct {
	Line     string
	Operator string
	From     string
	To       string
	Metres   int
	Stops    int
}

// String prints a leg the way an itinerary does.
func (l Leg) String() string {
	return fmt.Sprintf("%s %s %s-%s %d stops %d m", l.Line, l.Operator, l.From, l.To, l.Stops, l.Metres)
}

// Path is the route a passenger is taken to have travelled.
type Path struct {
	From   string
	To     string
	Metres int
	Legs   []Leg
}

// Transfers is how many changes of line the route needs.
func (p Path) Transfers() int {
	if len(p.Legs) == 0 {
		return 0
	}
	return len(p.Legs) - 1
}

// Continuous reports whether the legs of the route join up: the route has to
// start where the passenger entered, end where they left, and every leg has to
// begin at the station the leg before it ended at.
func (p Path) Continuous() bool {
	if len(p.Legs) == 0 {
		return p.From == p.To
	}
	if p.Legs[0].From != p.From || p.Legs[len(p.Legs)-1].To != p.To {
		return false
	}
	for i := 1; i < len(p.Legs); i++ {
		if p.Legs[i].From != p.Legs[i-1].To {
			return false
		}
	}
	return true
}

// Operators lists the operators that carry the passenger, in the order they do.
func (p Path) Operators() []string {
	var out []string
	for _, leg := range p.Legs {
		if len(out) > 0 && out[len(out)-1] == leg.Operator {
			continue
		}
		seen := false
		for _, code := range out {
			if code == leg.Operator {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, leg.Operator)
		}
	}
	return out
}

// MetresBy adds up how far each operator carried the passenger.
func (p Path) MetresBy() map[string]int {
	out := make(map[string]int, len(p.Legs))
	for _, leg := range p.Legs {
		out[leg.Operator] += leg.Metres
	}
	return out
}

// Describe prints the route as an itinerary.
func (p Path) Describe() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s to %s, %d m, %d transfers\n", p.From, p.To, p.Metres, p.Transfers())
	for i, leg := range p.Legs {
		fmt.Fprintf(&b, "  %d. %s\n", i+1, leg)
	}
	return b.String()
}

func (p Path) clone() Path {
	legs := make([]Leg, len(p.Legs))
	copy(legs, p.Legs)
	p.Legs = legs
	return p
}

type edge struct {
	to       string
	metres   int
	line     string
	operator string
}

// Network is the line map.
type Network struct {
	stations map[string]*Station
	order    []string
	lines    map[string]Line
	lineList []string
	edges    map[string][]edge
	cache    map[string]Path
}

// New builds a network from a set of lines.
func New(lines ...Line) (*Network, error) {
	n := &Network{
		stations: make(map[string]*Station),
		lines:    make(map[string]Line),
		edges:    make(map[string][]edge),
		cache:    make(map[string]Path),
	}
	for _, line := range lines {
		if len(line.Stations) < 2 {
			return nil, fmt.Errorf("line %s needs at least two stations", line.Code)
		}
		if len(line.Metres) != len(line.Stations)-1 {
			return nil, fmt.Errorf("line %s has %d stations and %d distances",
				line.Code, len(line.Stations), len(line.Metres))
		}
		if _, taken := n.lines[line.Code]; taken {
			return nil, fmt.Errorf("line %s is already on the map", line.Code)
		}
		n.lines[line.Code] = line
		n.lineList = append(n.lineList, line.Code)
		for i, code := range line.Stations {
			station, known := n.stations[code]
			if !known {
				station = &Station{Code: code, Name: Names[code]}
				if station.Name == "" {
					return nil, fmt.Errorf("station %s has no name", code)
				}
				n.stations[code] = station
				n.order = append(n.order, code)
			}
			station.Lines = append(station.Lines, line.Code)
			if i == 0 {
				continue
			}
			previous := line.Stations[i-1]
			metres := line.Metres[i-1]
			if metres <= 0 {
				return nil, fmt.Errorf("line %s has a run of %d m between %s and %s",
					line.Code, metres, previous, code)
			}
			n.edges[previous] = append(n.edges[previous], edge{to: code, metres: metres, line: line.Code, operator: line.Operator})
			n.edges[code] = append(n.edges[code], edge{to: previous, metres: metres, line: line.Code, operator: line.Operator})
		}
	}
	sort.Strings(n.order)
	sort.Strings(n.lineList)
	for _, station := range n.stations {
		sort.Strings(station.Lines)
	}
	return n, nil
}

// Station looks a station up by code.
func (n *Network) Station(code string) (Station, error) {
	station, known := n.stations[strings.ToUpper(strings.TrimSpace(code))]
	if !known {
		return Station{}, fmt.Errorf("%q is not a station on this network", code)
	}
	return *station, nil
}

// Known reports whether a station code is on the network.
func (n *Network) Known(code string) bool {
	_, ok := n.stations[strings.ToUpper(strings.TrimSpace(code))]
	return ok
}

// Stations lists every station in code order.
func (n *Network) Stations() []Station {
	out := make([]Station, 0, len(n.order))
	for _, code := range n.order {
		out = append(out, *n.stations[code])
	}
	return out
}

// Lines lists every line in code order.
func (n *Network) Lines() []Line {
	out := make([]Line, 0, len(n.lineList))
	for _, code := range n.lineList {
		out = append(out, n.lines[code])
	}
	return out
}

// OperatorAt is the operator that runs the gates at a station: the first line to
// serve it in code order. An interchange is gated once, by whichever operator
// built it, and that is who keeps the handling fee when a passenger enters there
// without going anywhere.
func (n *Network) OperatorAt(station string) string {
	held, known := n.stations[strings.ToUpper(strings.TrimSpace(station))]
	if !known || len(held.Lines) == 0 {
		return ""
	}
	return n.lines[held.Lines[0]].Operator
}

// Operators lists every operator on the network in code order.
func (n *Network) Operators() []string {
	seen := make(map[string]bool, len(n.lineList))
	var out []string
	for _, code := range n.lineList {
		operator := n.lines[code].Operator
		if seen[operator] {
			continue
		}
		seen[operator] = true
		out = append(out, operator)
	}
	sort.Strings(out)
	return out
}

// Route works out the way a passenger is taken to have travelled between two
// stations. Routes are worked out once and kept, because a fare system asks for
// the same handful of station pairs over and over; the caller is handed its own
// copy of the legs so that whatever it does with them cannot reach the map.
func (n *Network) Route(from, to string) (Path, error) {
	start := strings.ToUpper(strings.TrimSpace(from))
	end := strings.ToUpper(strings.TrimSpace(to))
	if !n.Known(start) {
		return Path{}, fmt.Errorf("%q is not a station on this network", from)
	}
	if !n.Known(end) {
		return Path{}, fmt.Errorf("%q is not a station on this network", to)
	}
	if start == end {
		return Path{From: start, To: end}, nil
	}
	key := start + ">" + end
	path, held := n.cache[key]
	if !held {
		computed, err := n.shortest(start, end)
		if err != nil {
			return Path{}, err
		}
		n.cache[key] = computed
		path = computed
	}
	return path.clone(), nil
}

type state struct {
	station string
	line    string
}

func (n *Network) shortest(from, to string) (Path, error) {
	cost := map[state]int{{station: from}: 0}
	back := map[state]state{}
	along := map[state]edge{}
	done := map[state]bool{}
	for {
		current, ok := cheapest(cost, done)
		if !ok {
			break
		}
		if current.station == to {
			return n.assemble(from, to, current, back, along), nil
		}
		done[current] = true
		for _, next := range n.edges[current.station] {
			reached := state{station: next.to, line: next.line}
			if done[reached] {
				continue
			}
			price := cost[current] + next.metres
			if current.line != "" && current.line != next.line {
				price += TransferMetres
			}
			if held, seen := cost[reached]; seen && held <= price {
				continue
			}
			cost[reached] = price
			back[reached] = current
			along[reached] = next
		}
	}
	return Path{}, fmt.Errorf("there is no route from %s to %s", from, to)
}

// cheapest picks the cheapest state not yet settled. Ties are broken by station
// and line code so that a network with two equally short routes always answers
// with the same one.
func cheapest(cost map[state]int, done map[state]bool) (state, bool) {
	var best state
	found := false
	for candidate, price := range cost {
		if done[candidate] {
			continue
		}
		if !found || price < cost[best] || (price == cost[best] && ranks(candidate, best)) {
			best, found = candidate, true
		}
	}
	return best, found
}

func ranks(one, two state) bool {
	if one.station != two.station {
		return one.station < two.station
	}
	return one.line < two.line
}

func (n *Network) assemble(from, to string, goal state, back map[state]state, along map[state]edge) Path {
	var walked []edge
	for at := goal; at.line != ""; at = back[at] {
		walked = append(walked, along[at])
	}
	for i, j := 0, len(walked)-1; i < j; i, j = i+1, j-1 {
		walked[i], walked[j] = walked[j], walked[i]
	}
	path := Path{From: from, To: to}
	at := from
	for _, step := range walked {
		if len(path.Legs) > 0 && path.Legs[len(path.Legs)-1].Line == step.line {
			last := &path.Legs[len(path.Legs)-1]
			last.To = step.to
			last.Metres += step.metres
			last.Stops++
		} else {
			path.Legs = append(path.Legs, Leg{
				Line: step.line, Operator: step.operator,
				From: at, To: step.to, Metres: step.metres, Stops: 1,
			})
		}
		path.Metres += step.metres
		at = step.to
	}
	return path
}

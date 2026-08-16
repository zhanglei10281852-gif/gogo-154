// Package journey turns the taps a passenger makes at the gates into a journey.
//
// A gate produces two events, one on the way in and one on the way out, and the
// two arrive separately. Everything the fare system knows about a journey has to
// be worked out from that pair: where the passenger went, how far, how long they
// took, and whether the pair makes sense at all. A tap that cannot be paired is
// not a cheap journey, it is a journey the system has no record of, and it has to
// be said so rather than guessed at.
package journey

import (
	"fmt"
	"time"

	"farecut/internal/money"
	"farecut/internal/network"
	"farecut/internal/tariff"
)

// Kinds of tap.
const (
	// In is a tap at the gate on the way in.
	In = "in"
	// Out is a tap at the gate on the way out.
	Out = "out"
)

// Flags a journey can carry.
const (
	// SameStation marks a passenger who left the station they entered.
	SameStation = "same-station"
	// Overstay marks a journey that took longer than the system allows for.
	Overstay = "overstay"
)

// MaxJourney is how long a journey may take before it is treated as an overstay
// and charged the highest fare on the poster.
const MaxJourney = 3 * time.Hour

// SameStationGrace is how long a passenger may spend inside the gates of the
// station they entered before leaving it again counts as an overstay.
const SameStationGrace = 20 * time.Minute

// Error codes.
const (
	// NoEntry is a tap out with no record of the passenger entering.
	NoEntry = "no-entry"
	// AlreadyIn is a tap in while the card is already inside the gates.
	AlreadyIn = "already-in"
	// OutOfOrder is a tap out stamped before the tap in it pairs with.
	OutOfOrder = "out-of-order"
	// UnknownStation is a tap at a station that is not on the network.
	UnknownStation = "unknown-station"
	// UnknownKind is a tap that is neither in nor out.
	UnknownKind = "unknown-kind"
	// NoCard is a tap with no card on it.
	NoCard = "no-card"
	// NoRoute is a pair of stations with no route between them.
	NoRoute = "no-route"
	// RouteBroken is a route whose legs do not join up.
	RouteBroken = "route-broken"
)

// Error is something wrong with a tap or with the pair it makes.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func problem(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Tap is one event from a gate.
type Tap struct {
	Card    string
	Station string
	Kind    string
	At      time.Time
}

// Journey is a completed trip, priced at the full fare before any discount.
type Journey struct {
	Card   string
	From   string
	To     string
	In     time.Time
	Out    time.Time
	Metres int
	Legs   []network.Leg
	Full   money.Cents
	Flags  []string
}

// Minutes is how long the journey took.
func (j Journey) Minutes() int { return int(j.Out.Sub(j.In) / time.Minute) }

// Has reports whether the journey carries a flag.
func (j Journey) Has(flag string) bool {
	for _, held := range j.Flags {
		if held == flag {
			return true
		}
	}
	return false
}

// Operators lists the operators that carried the passenger, in the order they
// did.
func (j Journey) Operators() []string {
	path := network.Path{From: j.From, To: j.To, Legs: j.Legs}
	return path.Operators()
}

// EntryOperator is the operator whose gates the passenger came in through. It
// keeps the handling fee out of the fare, whoever carried them afterwards.
func (j Journey) EntryOperator() string {
	if len(j.Legs) == 0 {
		return ""
	}
	return j.Legs[0].Operator
}

// Register holds the passengers who are inside the gates.
type Register struct {
	net  *network.Network
	open map[string]Tap
}

// NewRegister starts an empty register on a network.
func NewRegister(net *network.Network) *Register {
	return &Register{net: net, open: make(map[string]Tap)}
}

// Open reports the tap a card is currently inside the gates on.
func (r *Register) Open(card string) (Tap, bool) {
	held, ok := r.open[card]
	return held, ok
}

// OpenCount is how many cards are inside the gates.
func (r *Register) OpenCount() int { return len(r.open) }

// Inside lists the cards that are inside the gates, in card order.
func (r *Register) Inside() []string {
	out := make([]string, 0, len(r.open))
	for card := range r.open {
		out = append(out, card)
	}
	sortStrings(out)
	return out
}

func (r *Register) check(t Tap) error {
	if t.Card == "" {
		return problem(NoCard, "a tap has to carry a card")
	}
	if t.Kind != In && t.Kind != Out {
		return problem(UnknownKind, "%q is neither %s nor %s", t.Kind, In, Out)
	}
	if !r.net.Known(t.Station) {
		return problem(UnknownStation, "%q is not a station on this network", t.Station)
	}
	if t.At.IsZero() {
		return problem(UnknownKind, "a tap has to carry the time it was made")
	}
	return nil
}

// TapIn records a passenger going in through the gates.
func (r *Register) TapIn(t Tap) error {
	if t.Kind == "" {
		t.Kind = In
	}
	if err := r.check(t); err != nil {
		return err
	}
	if t.Kind != In {
		return problem(UnknownKind, "a tap in cannot be a tap %s", t.Kind)
	}
	if held, inside := r.open[t.Card]; inside {
		return problem(AlreadyIn, "card %s is already inside the gates at %s since %s",
			t.Card, held.Station, held.At.Format(time.RFC3339))
	}
	r.open[t.Card] = t
	return nil
}

// TapOut records a passenger going out through the gates and prices the journey
// at the full fare.
func (r *Register) TapOut(t Tap) (Journey, error) {
	if t.Kind == "" {
		t.Kind = Out
	}
	if err := r.check(t); err != nil {
		return Journey{}, err
	}
	if t.Kind != Out {
		return Journey{}, problem(UnknownKind, "a tap out cannot be a tap %s", t.Kind)
	}
	entry, entered := r.open[t.Card]
	if !entered {
		return Journey{}, problem(NoEntry,
			"card %s left %s with no record of entering", t.Card, t.Station)
	}
	delete(r.open, t.Card)
	if t.At.Before(entry.At) {
		return Journey{}, problem(OutOfOrder,
			"card %s left %s at %s, before it entered %s at %s",
			t.Card, t.Station, t.At.Format(time.RFC3339),
			entry.Station, entry.At.Format(time.RFC3339))
	}
	trip := Journey{Card: t.Card, From: entry.Station, To: t.Station, In: entry.At, Out: t.At}
	if entry.Station == t.Station {
		trip.Flags = append(trip.Flags, SameStation)
		trip.Full = tariff.Minimum()
		if t.At.Sub(entry.At) > SameStationGrace {
			trip.Flags = append(trip.Flags, Overstay)
			trip.Full = tariff.Maximum()
		}
		return trip, nil
	}
	path, err := r.net.Route(entry.Station, t.Station)
	if err != nil {
		return Journey{}, problem(NoRoute, "%v", err)
	}
	if !path.Continuous() {
		return Journey{}, problem(RouteBroken,
			"the route from %s to %s does not join up: %s", entry.Station, t.Station, path.Describe())
	}
	trip.Metres = path.Metres
	trip.Legs = path.Legs
	trip.Full = tariff.Fare(path.Metres)
	if t.At.Sub(entry.At) > MaxJourney {
		trip.Flags = append(trip.Flags, Overstay)
		trip.Full = tariff.Maximum()
	}
	return trip, nil
}

func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

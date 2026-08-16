// Package clearing splits what a passenger paid between the operators that
// carried them.
//
// The rule is simple to state and fiddly to get right: the entry gate keeps a
// handling fee, and what is left is divided in proportion to the distance each
// operator carried the passenger. Every share is whole cents, so the shares are
// rounded down and the few cents left over go to the largest share. The point of
// doing it that way is that the shares always add back up to what the passenger
// paid, which is the only thing the day's books can be checked against.
//
// Not every operator on the map is a party to the settlement agreement. A line
// run under concession bills the authority directly, so it is listed in a split
// with its share worked out the same way but with no settlement account against
// it.
package clearing

import (
	"fmt"
	"sort"
	"strings"

	"farecut/internal/money"
	"farecut/internal/network"
)

// Party is an operator that settles through this scheme.
type Party struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Account string `json:"account"`
}

// Share is one operator's part of one fare.
type Share struct {
	Operator string
	Name     string
	Account  string
	Member   bool
	Metres   int
	Gate     money.Cents
	Amount   money.Cents
}

// Total is the whole of this operator's part of the fare.
func (s Share) Total() money.Cents { return s.Gate + s.Amount }

// Scheme is the settlement agreement: who is a party to it and where their money
// goes.
type Scheme struct {
	parties map[string]*Party
	order   []string
}

// NewScheme sets up a settlement agreement.
func NewScheme(parties ...Party) *Scheme {
	s := &Scheme{parties: make(map[string]*Party, len(parties))}
	for _, party := range parties {
		held := party
		s.parties[party.Code] = &held
		s.order = append(s.order, party.Code)
	}
	sort.Strings(s.order)
	return s
}

// Of looks an operator up in the settlement agreement. It answers with nothing
// when the operator is not a party to it, which is what a concession looks like.
func (s *Scheme) Of(code string) *Party {
	return s.parties[code]
}

// Member reports whether an operator is a party to the agreement.
func (s *Scheme) Member(code string) bool { return s.parties[code] != nil }

// Parties lists the operators that settle through this scheme, in code order.
func (s *Scheme) Parties() []Party {
	out := make([]Party, 0, len(s.order))
	for _, code := range s.order {
		out = append(out, *s.parties[code])
	}
	return out
}

// Split divides what a passenger paid between the operators that carried them.
// The gate fee goes to the operator named as the entry gate, and the rest is
// shared in proportion to the distance carried.
func (s *Scheme) Split(paid, gate money.Cents, entry string, legs []network.Leg) ([]Share, error) {
	if paid < 0 {
		return nil, fmt.Errorf("a fare of %s cannot be cleared", paid)
	}
	if entry == "" {
		return nil, fmt.Errorf("a fare cannot be cleared without an entry operator")
	}
	if gate > paid {
		gate = paid
	}
	var codes []string
	metres := make(map[string]int)
	total := 0
	seen := func(code string) {
		if _, held := metres[code]; !held {
			metres[code] = 0
			codes = append(codes, code)
		}
	}
	seen(entry)
	for _, leg := range legs {
		if leg.Operator == "" {
			return nil, fmt.Errorf("a leg on line %s has no operator", leg.Line)
		}
		if leg.Metres < 0 {
			return nil, fmt.Errorf("a leg on line %s runs %d m", leg.Line, leg.Metres)
		}
		seen(leg.Operator)
		metres[leg.Operator] += leg.Metres
		total += leg.Metres
	}

	shares := make([]Share, 0, len(codes))
	for _, code := range codes {
		share := Share{Operator: code, Name: nameOf(code), Metres: metres[code]}
		if party := s.Of(code); party != nil {
			share.Name, share.Account, share.Member = party.Name, party.Account, true
		}
		if code == entry {
			share.Gate = gate
		}
		shares = append(shares, share)
	}

	rest := paid - gate
	if total == 0 {
		for i := range shares {
			if shares[i].Operator == entry {
				shares[i].Amount = rest
			}
		}
		return shares, nil
	}
	handed := money.Zero
	for i := range shares {
		shares[i].Amount = money.Share(rest, shares[i].Metres, total)
		handed += shares[i].Amount
	}
	if left := rest - handed; left != 0 {
		shares[largest(shares)].Amount += left
	}
	return shares, nil
}

// nameOf is what an operator is called. An operator that is not a party to the
// agreement still has a name on the line map.
func nameOf(code string) string {
	if listed := network.OperatorNames[code]; listed != "" {
		return listed
	}
	return code
}

// largest is the share the rounding remainder goes to: the biggest share, and the
// earliest of them if two are the same size.
func largest(shares []Share) int {
	best := 0
	for i := 1; i < len(shares); i++ {
		if shares[i].Amount > shares[best].Amount {
			best = i
		}
	}
	return best
}

// Total adds up a split.
func Total(shares []Share) money.Cents {
	total := money.Zero
	for _, share := range shares {
		total += share.Total()
	}
	return total
}

// Render prints a split the way a settlement advice does.
func Render(shares []Share) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-5s %-28s %-12s %8s %8s %8s\n",
		"code", "operator", "account", "metres", "gate", "amount")
	for _, share := range shares {
		account := share.Account
		if account == "" {
			account = "-"
		}
		fmt.Fprintf(&b, "%-5s %-28s %-12s %8d %8s %8s\n",
			share.Operator, share.Name, account, share.Metres, share.Gate, share.Amount)
	}
	fmt.Fprintf(&b, "total %s\n", Total(shares))
	return b.String()
}

// Package tariff turns a distance into a fare.
//
// The fare is banded: everything up to the first boundary costs the entry fare,
// and each further band costs a little more. The bands get wider as the distance
// grows, which is how a city keeps a long commute affordable without giving away
// short hops. A journey that lands exactly on a boundary belongs to the band that
// boundary closes, because the boundary is written on the fare poster as the last
// distance that still costs the lower fare.
package tariff

import (
	"fmt"
	"strings"

	"farecut/internal/money"
)

// Band is one line of the fare poster: every journey up to and including
// UpToMetres costs Fare.
type Band struct {
	UpToMetres int
	Fare       money.Cents
}

// bands is the fare poster in force. The last band has no upper boundary and
// catches everything longer than the one before it.
var bands = []Band{
	{UpToMetres: 4000, Fare: 200},
	{UpToMetres: 9000, Fare: 300},
	{UpToMetres: 14000, Fare: 400},
	{UpToMetres: 21000, Fare: 500},
	{UpToMetres: 28000, Fare: 600},
	{UpToMetres: 36000, Fare: 700},
	{UpToMetres: 45000, Fare: 800},
	{UpToMetres: 0, Fare: 900},
}

// GateCents is the handling fee the station a passenger entered at keeps out of
// every fare, whoever carried them afterwards.
const GateCents = money.Cents(20)

// Table lists the fare poster.
func Table() []Band {
	out := make([]Band, len(bands))
	copy(out, bands)
	return out
}

// Minimum is the entry fare, which is what the shortest journey costs.
func Minimum() money.Cents { return bands[0].Fare }

// Maximum is the highest fare on the poster, which is what a journey with no
// usable record costs.
func Maximum() money.Cents { return bands[len(bands)-1].Fare }

// Fare is what a journey of this many metres costs.
func Fare(metres int) money.Cents {
	if metres < 0 {
		return Minimum()
	}
	for _, band := range bands {
		if band.UpToMetres == 0 {
			continue
		}
		if metres <= band.UpToMetres {
			return band.Fare
		}
	}
	return Maximum()
}

// Of reports which band a distance falls in, counting from one, along with the
// fare. The band number is what appears on a fare enquiry.
func Of(metres int) (int, money.Cents) {
	fare := Fare(metres)
	for i, band := range bands {
		if band.Fare == fare {
			return i + 1, fare
		}
	}
	return len(bands), fare
}

// Boundaries lists the distances at which the fare goes up.
func Boundaries() []int {
	var out []int
	for _, band := range bands {
		if band.UpToMetres == 0 {
			continue
		}
		out = append(out, band.UpToMetres)
	}
	return out
}

// Render prints the fare poster.
func Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-5s %-18s %s\n", "band", "distance", "fare")
	for i, band := range bands {
		distance := fmt.Sprintf("up to %d m", band.UpToMetres)
		if band.UpToMetres == 0 {
			distance = "beyond the last band"
		}
		fmt.Fprintf(&b, "%-5d %-18s %s\n", i+1, distance, band.Fare)
	}
	fmt.Fprintf(&b, "gate handling fee %s per journey\n", GateCents)
	return b.String()
}

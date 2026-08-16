// Package scenario holds the tap sequences the service ships with.
//
// A fare system is hard to look at from the outside: nothing happens until a
// gate produces an event, and the interesting cases are the ones that are awkward
// to arrange on purpose. These sequences are the ones worth being able to replay
// on demand, offline, against exactly the code that runs in production.
package scenario

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Step is one tap in a sequence.
type Step struct {
	Card    string
	Station string
	Kind    string
	At      string
}

// When reads the time on a step.
func (s Step) When() (time.Time, error) {
	at, err := time.Parse(time.RFC3339, s.At)
	if err != nil {
		return time.Time{}, fmt.Errorf("step at %q: %v", s.At, err)
	}
	return at, nil
}

// Scenario is a named sequence of taps.
type Scenario struct {
	Name  string
	About string
	Steps []Step
}

var all = []Scenario{
	{
		Name:  "commute",
		About: "one card out to Lakeside in the morning and back in the evening",
		Steps: []Step{
			{Card: "C-1001", Station: "WGT", Kind: "in", At: "2026-08-17T07:42:00Z"},
			{Card: "C-1001", Station: "LKS", Kind: "out", At: "2026-08-17T08:19:00Z"},
			{Card: "C-1001", Station: "LKS", Kind: "in", At: "2026-08-17T17:58:00Z"},
			{Card: "C-1001", Station: "WGT", Kind: "out", At: "2026-08-17T18:36:00Z"},
		},
	},
	{
		Name:  "harbour",
		About: "one card from Westgate out to Ferry Road, carried by three operators",
		Steps: []Step{
			{Card: "C-2002", Station: "WGT", Kind: "in", At: "2026-08-17T09:05:00Z"},
			{Card: "C-2002", Station: "FER", Kind: "out", At: "2026-08-17T09:58:00Z"},
		},
	},
	{
		Name:  "airport",
		About: "one card from Westgate to the Airport, part of it on the concession line",
		Steps: []Step{
			{Card: "C-3003", Station: "WGT", Kind: "in", At: "2026-08-17T05:20:00Z"},
			{Card: "C-3003", Station: "APT", Kind: "out", At: "2026-08-17T06:11:00Z"},
		},
	},
	{
		Name:  "stranded",
		About: "one card that leaves Central with no record of ever entering",
		Steps: []Step{
			{Card: "C-4004", Station: "CEN", Kind: "out", At: "2026-08-17T12:30:00Z"},
		},
	},
	{
		Name:  "overstay",
		About: "one card that spends five hours inside the gates",
		Steps: []Step{
			{Card: "C-5005", Station: "WGT", Kind: "in", At: "2026-08-17T08:00:00Z"},
			{Card: "C-5005", Station: "OAK", Kind: "out", At: "2026-08-17T13:04:00Z"},
		},
	},
	{
		Name:  "roundtrip",
		About: "one card in and out of Museum again twenty minutes later",
		Steps: []Step{
			{Card: "C-7007", Station: "MUS", Kind: "in", At: "2026-08-17T10:00:00Z"},
			{Card: "C-7007", Station: "MUS", Kind: "out", At: "2026-08-17T10:12:00Z"},
		},
	},
	{
		Name:  "daycap",
		About: "one card making eight journeys, climbing the whole daily ladder",
		Steps: []Step{
			{Card: "C-6006", Station: "WGT", Kind: "in", At: "2026-08-17T06:10:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "out", At: "2026-08-17T06:48:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "in", At: "2026-08-17T07:20:00Z"},
			{Card: "C-6006", Station: "WGT", Kind: "out", At: "2026-08-17T07:58:00Z"},
			{Card: "C-6006", Station: "WGT", Kind: "in", At: "2026-08-17T09:05:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "out", At: "2026-08-17T09:43:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "in", At: "2026-08-17T11:00:00Z"},
			{Card: "C-6006", Station: "WGT", Kind: "out", At: "2026-08-17T11:38:00Z"},
			{Card: "C-6006", Station: "WGT", Kind: "in", At: "2026-08-17T13:15:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "out", At: "2026-08-17T13:53:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "in", At: "2026-08-17T15:02:00Z"},
			{Card: "C-6006", Station: "WGT", Kind: "out", At: "2026-08-17T15:40:00Z"},
			{Card: "C-6006", Station: "WGT", Kind: "in", At: "2026-08-17T17:10:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "out", At: "2026-08-17T17:48:00Z"},
			{Card: "C-6006", Station: "LKS", Kind: "in", At: "2026-08-17T19:30:00Z"},
			{Card: "C-6006", Station: "WGT", Kind: "out", At: "2026-08-17T20:08:00Z"},
		},
	},
}

// All lists the sequences the service ships with, in name order.
func All() []Scenario {
	out := make([]Scenario, len(all))
	copy(out, all)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	for i := range out {
		steps := make([]Step, len(out[i].Steps))
		copy(steps, out[i].Steps)
		out[i].Steps = steps
	}
	return out
}

// Names lists the sequence names.
func Names() []string {
	out := make([]string, 0, len(all))
	for _, held := range All() {
		out = append(out, held.Name)
	}
	return out
}

// Of looks a sequence up by name.
func Of(name string) (Scenario, bool) {
	wanted := strings.ToLower(strings.TrimSpace(name))
	for _, held := range All() {
		if held.Name == wanted {
			return held, true
		}
	}
	return Scenario{}, false
}

// Render lists the sequences with what each one is for.
func Render() string {
	var b strings.Builder
	for _, held := range All() {
		fmt.Fprintf(&b, "%-10s %2d taps  %s\n", held.Name, len(held.Steps), held.About)
	}
	return b.String()
}

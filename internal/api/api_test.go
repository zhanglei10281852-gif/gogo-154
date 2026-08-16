package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"farecut/internal/clearing"
	"farecut/internal/network"
)

func service(t *testing.T) http.Handler {
	t.Helper()
	scheme := clearing.NewScheme(
		clearing.Party{Code: "MTC", Name: "Meridian Transit Company", Account: "MTC-0001"},
		clearing.Party{Code: "NRL", Name: "Northrail", Account: "NRL-0044"},
		clearing.Party{Code: "HSL", Name: "Harbour and Southern Lines", Account: "HSL-0107"},
	)
	return New(network.City(), scheme).Handler()
}

func ask(t *testing.T, handler http.Handler, method, path, body string, want int) map[string]any {
	t.Helper()
	result, err := Call(handler, method, path, body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	if result.Status != want {
		t.Fatalf("%s %s answered %d, want %d:\n%s", method, path, result.Status, want, result.Body)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(result.Body), &out); err != nil {
		t.Fatalf("%s %s did not answer with JSON: %v\n%s", method, path, err, result.Body)
	}
	return out
}

func number(t *testing.T, body map[string]any, key string) float64 {
	t.Helper()
	value, held := body[key]
	if !held {
		t.Fatalf("the answer has no %q: %v", key, body)
	}
	out, ok := value.(float64)
	if !ok {
		t.Fatalf("%q is %T, not a number", key, value)
	}
	return out
}

func cents(t *testing.T, body map[string]any, key string) float64 {
	t.Helper()
	held, ok := body[key].(map[string]any)
	if !ok {
		t.Fatalf("%q is not an amount: %v", key, body[key])
	}
	return number(t, held, "cents")
}

func TestHealthAndMissingEndpoints(t *testing.T) {
	handler := service(t)
	body := ask(t, handler, "GET", "/v1/health", "", http.StatusOK)
	if body["status"] != "ok" {
		t.Fatalf("the service says %v", body["status"])
	}
	if number(t, body, "stations") != 23 || number(t, body, "lines") != 5 {
		t.Fatalf("the service reports %v stations and %v lines", body["stations"], body["lines"])
	}
	if number(t, body, "journeys") != 0 || number(t, body, "inside") != 0 {
		t.Fatalf("a fresh service reports %v journeys", body["journeys"])
	}
	missing := ask(t, handler, "GET", "/v1/nothing", "", http.StatusNotFound)
	if missing["error"] == nil {
		t.Fatalf("a missing endpoint answered %v", missing)
	}
}

func TestStationsAndLines(t *testing.T) {
	handler := service(t)
	stations := ask(t, handler, "GET", "/v1/stations", "", http.StatusOK)
	if number(t, stations, "count") != 23 {
		t.Fatalf("the service lists %v stations", stations["count"])
	}
	listed, ok := stations["stations"].([]any)
	if !ok || len(listed) != 23 {
		t.Fatalf("the station list is %T", stations["stations"])
	}
	first, ok := listed[0].(map[string]any)
	if !ok || first["code"] != "APT" {
		t.Fatalf("the first station is %v", listed[0])
	}
	lines := ask(t, handler, "GET", "/v1/lines", "", http.StatusOK)
	if number(t, lines, "count") != 5 {
		t.Fatalf("the service lists %v lines", lines["count"])
	}
}

func TestRoutesInTravelOrder(t *testing.T) {
	handler := service(t)
	body := ask(t, handler, "GET", "/v1/routes?from=WGT&to=FER", "", http.StatusOK)
	if number(t, body, "metres") != 19100 || number(t, body, "transfers") != 2 {
		t.Fatalf("the route is %v m over %v transfers", body["metres"], body["transfers"])
	}
	if body["continuous"] != true {
		t.Fatalf("the route does not join up: %v", body)
	}
	if cents(t, body, "fare") != 500 || number(t, body, "band") != 4 {
		t.Fatalf("the route costs %v in band %v", body["fare"], body["band"])
	}
	legs, ok := body["legs"].([]any)
	if !ok || len(legs) != 3 {
		t.Fatalf("the route has legs %v", body["legs"])
	}
	first := legs[0].(map[string]any)
	if first["line"] != "L1" || first["operator"] != "MTC" || first["from"] != "WGT" {
		t.Fatalf("the first leg is %v", first)
	}
}

func TestRoutesThatAreRefused(t *testing.T) {
	handler := service(t)
	for _, path := range []string{
		"/v1/routes",
		"/v1/routes?from=WGT",
		"/v1/routes?to=FER",
	} {
		body := ask(t, handler, "GET", path, "", http.StatusBadRequest)
		if body["error"] == nil {
			t.Fatalf("%s answered %v", path, body)
		}
	}
	unknown := ask(t, handler, "GET", "/v1/routes?from=WGT&to=ZZZ", "", http.StatusNotFound)
	if unknown["error"] == nil {
		t.Fatalf("an unknown station answered %v", unknown)
	}
	bad := ask(t, handler, "GET", "/v1/routes?from=WGT&to=FER&sort=sideways", "", http.StatusBadRequest)
	if bad["error"] == nil {
		t.Fatalf("an unknown sort answered %v", bad)
	}
}

func TestFares(t *testing.T) {
	handler := service(t)
	poster := ask(t, handler, "GET", "/v1/fares", "", http.StatusOK)
	if cents(t, poster, "minimum") != 200 || cents(t, poster, "maximum") != 900 {
		t.Fatalf("the poster runs from %v to %v", poster["minimum"], poster["maximum"])
	}
	if cents(t, poster, "gate") != 20 {
		t.Fatalf("the gate fee is %v", poster["gate"])
	}
	bands, ok := poster["bands"].([]any)
	if !ok || len(bands) != 8 {
		t.Fatalf("the poster has bands %v", poster["bands"])
	}
	one := ask(t, handler, "GET", "/v1/fares?metres=13900", "", http.StatusOK)
	if cents(t, one, "fare") != 400 || number(t, one, "band") != 3 {
		t.Fatalf("13900 m costs %v in band %v", one["fare"], one["band"])
	}
	for _, path := range []string{"/v1/fares?metres=abc", "/v1/fares?metres=-4"} {
		body := ask(t, handler, "GET", path, "", http.StatusBadRequest)
		if body["error"] == nil {
			t.Fatalf("%s answered %v", path, body)
		}
	}
}

func TestTapsMakeAJourney(t *testing.T) {
	handler := service(t)
	in := ask(t, handler, "POST", "/v1/taps",
		`{"card":"C-1","station":"WGT","kind":"in","at":"2026-08-17T07:42:00Z"}`,
		http.StatusAccepted)
	if in["status"] != "inside" {
		t.Fatalf("the tap in answered %v", in)
	}
	out := ask(t, handler, "POST", "/v1/taps",
		`{"card":"C-1","station":"LKS","kind":"out","at":"2026-08-17T08:19:00Z"}`,
		http.StatusCreated)
	if out["from"] != "WGT" || out["to"] != "LKS" {
		t.Fatalf("the journey is %v to %v", out["from"], out["to"])
	}
	if number(t, out, "metres") != 13900 || number(t, out, "minutes") != 37 {
		t.Fatalf("the journey is %v m over %v minutes", out["metres"], out["minutes"])
	}
	if cents(t, out, "full") != 400 || cents(t, out, "charged") != 400 {
		t.Fatalf("the journey costs %v and was charged %v", out["full"], out["charged"])
	}
	if number(t, out, "percent") != 100 {
		t.Fatalf("the journey was charged at %v%%", out["percent"])
	}
	shares, ok := out["shares"].([]any)
	if !ok || len(shares) != 1 {
		t.Fatalf("the split is %v", out["shares"])
	}
	share := shares[0].(map[string]any)
	if share["operator"] != "MTC" || share["settles_here"] != true {
		t.Fatalf("the share is %v", share)
	}
}

func TestTapsThatAreRefused(t *testing.T) {
	handler := service(t)
	for _, want := range []struct {
		body   string
		status int
		code   string
	}{
		{`{"card":"C-2","station":"CEN","kind":"out","at":"2026-08-17T12:30:00Z"}`,
			http.StatusUnprocessableEntity, "no-entry"},
		{`{"card":"C-2","station":"ZZZ","kind":"in","at":"2026-08-17T12:30:00Z"}`,
			http.StatusBadRequest, "unknown-station"},
		{`{"card":"C-2","station":"CEN","kind":"sideways","at":"2026-08-17T12:30:00Z"}`,
			http.StatusBadRequest, "unknown-kind"},
		{`{"card":"C-2","station":"CEN","kind":"in","at":"not a time"}`,
			http.StatusBadRequest, "bad-time"},
		{`{"card":"C-2","station":"CEN","kind":"in","at":"2026-08-17T12:30:00Z","extra":1}`,
			http.StatusBadRequest, "bad-body"},
		{`not json`, http.StatusBadRequest, "bad-body"},
	} {
		body := ask(t, handler, "POST", "/v1/taps", want.body, want.status)
		failed, ok := body["error"].(map[string]any)
		if !ok {
			t.Fatalf("%s answered %v", want.body, body)
		}
		if failed["code"] != want.code {
			t.Fatalf("%s answered %v, want %q", want.body, failed["code"], want.code)
		}
	}
	// Tapping in twice is a conflict, and the first tap stands.
	ask(t, handler, "POST", "/v1/taps",
		`{"card":"C-3","station":"WGT","kind":"in","at":"2026-08-17T08:00:00Z"}`,
		http.StatusAccepted)
	again := ask(t, handler, "POST", "/v1/taps",
		`{"card":"C-3","station":"CEN","kind":"in","at":"2026-08-17T08:20:00Z"}`,
		http.StatusConflict)
	failed := again["error"].(map[string]any)
	if failed["code"] != "already-in" {
		t.Fatalf("tapping in twice answered %v", failed)
	}
}

func TestCardAndJourneys(t *testing.T) {
	handler := service(t)
	ask(t, handler, "POST", "/v1/taps",
		`{"card":"C-4","station":"WGT","kind":"in","at":"2026-08-17T07:42:00Z"}`,
		http.StatusAccepted)
	ask(t, handler, "POST", "/v1/taps",
		`{"card":"C-4","station":"LKS","kind":"out","at":"2026-08-17T08:19:00Z"}`,
		http.StatusCreated)
	ask(t, handler, "POST", "/v1/taps",
		`{"card":"C-4","station":"LKS","kind":"in","at":"2026-08-17T17:58:00Z"}`,
		http.StatusAccepted)

	card := ask(t, handler, "GET", "/v1/cards/C-4", "", http.StatusOK)
	if number(t, card, "count") != 1 {
		t.Fatalf("C-4 has %v journeys", card["count"])
	}
	if cents(t, card, "charged") != 400 || cents(t, card, "spent") != 400 {
		t.Fatalf("C-4 was charged %v and the ladder says %v", card["charged"], card["spent"])
	}
	if card["agrees"] != true {
		t.Fatalf("C-4 does not agree with the ladder: %v", card)
	}
	inside, ok := card["inside"].(map[string]any)
	if !ok || inside["in"] != true || inside["station"] != "LKS" {
		t.Fatalf("C-4 is inside at %v", card["inside"])
	}

	empty := ask(t, handler, "GET", "/v1/cards/C-99", "", http.StatusOK)
	if number(t, empty, "count") != 0 || cents(t, empty, "charged") != 0 {
		t.Fatalf("an unused card reads %v", empty)
	}
	if inside, ok := empty["inside"].(map[string]any); !ok || inside["in"] != false {
		t.Fatalf("an unused card is inside: %v", empty["inside"])
	}

	all := ask(t, handler, "GET", "/v1/journeys", "", http.StatusOK)
	if number(t, all, "count") != 1 {
		t.Fatalf("the service holds %v journeys", all["count"])
	}
}

func TestScenariosAndReconciliation(t *testing.T) {
	handler := service(t)
	listed := ask(t, handler, "GET", "/v1/scenarios", "", http.StatusOK)
	if number(t, listed, "count") < 5 {
		t.Fatalf("the service ships %v scenarios", listed["count"])
	}
	missing := ask(t, handler, "POST", "/v1/scenarios/nothing", "", http.StatusNotFound)
	if missing["error"] == nil {
		t.Fatalf("an unknown scenario answered %v", missing)
	}

	run := ask(t, handler, "POST", "/v1/scenarios/commute", "", http.StatusOK)
	if run["name"] != "commute" {
		t.Fatalf("the run answered %v", run["name"])
	}
	steps, ok := run["steps"].([]any)
	if !ok || len(steps) != 4 {
		t.Fatalf("the run has steps %v", run["steps"])
	}

	split := ask(t, handler, "GET", "/v1/clearing", "", http.StatusOK)
	if number(t, split, "journeys") != 2 {
		t.Fatalf("the day holds %v journeys", split["journeys"])
	}
	if cents(t, split, "charged") != cents(t, split, "distributed") {
		t.Fatalf("the day charged %v and distributed %v",
			split["charged"], split["distributed"])
	}

	books := ask(t, handler, "GET", "/v1/reconciliation", "", http.StatusOK)
	if books["balanced"] != true {
		t.Fatalf("the books do not balance: %v", books)
	}
	if books["cards_agree"] != true {
		t.Fatalf("the cards do not agree with the ladder: %v", books["cards"])
	}
	if cents(t, books, "difference") != 0 {
		t.Fatalf("the books are out by %v", books["difference"])
	}
}

func TestARefusedTapInAScenarioIsReported(t *testing.T) {
	handler := service(t)
	run := ask(t, handler, "POST", "/v1/scenarios/stranded", "", http.StatusOK)
	steps := run["steps"].([]any)
	if len(steps) != 1 {
		t.Fatalf("the run has steps %v", run["steps"])
	}
	step := steps[0].(map[string]any)
	refused, ok := step["refused"].(map[string]any)
	if !ok {
		t.Fatalf("the step was not refused: %v", step)
	}
	if refused["code"] != "no-entry" {
		t.Fatalf("the step was refused with %v", refused)
	}
	if step["journey"] != nil {
		t.Fatalf("a refused tap produced a journey: %v", step["journey"])
	}
	books := ask(t, handler, "GET", "/v1/reconciliation", "", http.StatusOK)
	if number(t, books, "journeys") != 0 {
		t.Fatalf("a refused tap left %v journeys in the books", books["journeys"])
	}
}

func TestCallRefusesABadPath(t *testing.T) {
	handler := service(t)
	if _, err := Call(handler, "GET", "v1/health", ""); err == nil {
		t.Fatalf("a path without a slash should be refused")
	}
	result, err := Call(handler, "GET", "/v1/health", "")
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if !strings.Contains(result.Body, `"status": "ok"`) {
		t.Fatalf("the answer reads %s", result.Body)
	}
}

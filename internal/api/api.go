// Package api is the HTTP face of the fare service.
//
// Everything the service knows is reachable over a handful of endpoints: the line
// map, the fare poster, the route between two stations, the taps as they come in
// from the gates, and the day-end books. Nothing here decides anything on its own;
// each handler reads a request, hands it to the package that owns the rule, and
// writes the answer back as JSON.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"farecut/internal/clearing"
	"farecut/internal/discount"
	"farecut/internal/journey"
	"farecut/internal/ledger"
	"farecut/internal/money"
	"farecut/internal/network"
	"farecut/internal/scenario"
	"farecut/internal/tariff"
)

// Service is the running fare service.
type Service struct {
	net      *network.Network
	scheme   *clearing.Scheme
	register *journey.Register
	book     *ledger.Book
}

// New starts a service on a network and a settlement agreement.
func New(net *network.Network, scheme *clearing.Scheme) *Service {
	return &Service{
		net:      net,
		scheme:   scheme,
		register: journey.NewRegister(net),
		book:     ledger.New(net, scheme),
	}
}

// Handler routes requests to the handlers.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", s.health)
	mux.HandleFunc("GET /v1/stations", s.stations)
	mux.HandleFunc("GET /v1/lines", s.lines)
	mux.HandleFunc("GET /v1/routes", s.routes)
	mux.HandleFunc("GET /v1/fares", s.fares)
	mux.HandleFunc("POST /v1/taps", s.taps)
	mux.HandleFunc("GET /v1/journeys", s.journeys)
	mux.HandleFunc("GET /v1/cards/{card}", s.card)
	mux.HandleFunc("GET /v1/clearing", s.clearing)
	mux.HandleFunc("GET /v1/reconciliation", s.reconciliation)
	mux.HandleFunc("GET /v1/scenarios", s.scenarios)
	mux.HandleFunc("POST /v1/scenarios/{name}", s.runScenario)
	mux.HandleFunc("/", s.missing)
	return mux
}

type amount struct {
	Cents money.Cents `json:"cents"`
	Text  string      `json:"text"`
}

func cash(c money.Cents) amount { return amount{Cents: c, Text: c.String()} }

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(body)
}

func fail(w http.ResponseWriter, status int, code, format string, args ...any) {
	write(w, status, map[string]failure{"error": {Code: code, Message: fmt.Sprintf(format, args...)}})
}

func (s *Service) missing(w http.ResponseWriter, r *http.Request) {
	fail(w, http.StatusNotFound, "no-such-endpoint", "%s %s is not an endpoint of this service", r.Method, r.URL.Path)
}

func (s *Service) health(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"stations":  len(s.net.Stations()),
		"lines":     len(s.net.Lines()),
		"operators": s.net.Operators(),
		"parties":   s.scheme.Parties(),
		"inside":    s.register.OpenCount(),
		"journeys":  s.book.Count(),
	})
}

type stationBody struct {
	Code  string   `json:"code"`
	Name  string   `json:"name"`
	Lines []string `json:"lines"`
	Gates string   `json:"gates"`
}

func (s *Service) stations(w http.ResponseWriter, r *http.Request) {
	held := s.net.Stations()
	out := make([]stationBody, 0, len(held))
	for _, station := range held {
		out = append(out, stationBody{
			Code: station.Code, Name: station.Name, Lines: station.Lines,
			Gates: s.net.OperatorAt(station.Code),
		})
	}
	write(w, http.StatusOK, map[string]any{"count": len(out), "stations": out})
}

type lineBody struct {
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	Operator string   `json:"operator"`
	Stations []string `json:"stations"`
	Metres   []int    `json:"metres"`
	Length   int      `json:"length_metres"`
}

func (s *Service) lines(w http.ResponseWriter, r *http.Request) {
	held := s.net.Lines()
	out := make([]lineBody, 0, len(held))
	for _, line := range held {
		length := 0
		for _, run := range line.Metres {
			length += run
		}
		out = append(out, lineBody{
			Code: line.Code, Name: line.Name, Operator: line.Operator,
			Stations: line.Stations, Metres: line.Metres, Length: length,
		})
	}
	write(w, http.StatusOK, map[string]any{"count": len(out), "lines": out})
}

type legBody struct {
	Line     string `json:"line"`
	Operator string `json:"operator"`
	From     string `json:"from"`
	To       string `json:"to"`
	Stops    int    `json:"stops"`
	Metres   int    `json:"metres"`
}

func legs(held []network.Leg) []legBody {
	out := make([]legBody, 0, len(held))
	for _, leg := range held {
		out = append(out, legBody{
			Line: leg.Line, Operator: leg.Operator, From: leg.From, To: leg.To,
			Stops: leg.Stops, Metres: leg.Metres,
		})
	}
	return out
}

func (s *Service) routes(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, to := query.Get("from"), query.Get("to")
	if from == "" || to == "" {
		fail(w, http.StatusBadRequest, "missing-station", "a route needs both from and to")
		return
	}
	path, err := s.net.Route(from, to)
	if err != nil {
		fail(w, http.StatusNotFound, "no-route", "%v", err)
		return
	}
	// The legs come back in the order the passenger travels them, which is what an
	// itinerary wants. A settlement clerk reading the same route wants them grouped
	// by operator instead, and an engineer looking for the long runs wants the
	// longest first.
	switch order := query.Get("sort"); order {
	case "", "travel":
	case "operator":
		sort.SliceStable(path.Legs, func(i, j int) bool {
			return path.Legs[i].Operator < path.Legs[j].Operator
		})
	case "distance":
		sort.SliceStable(path.Legs, func(i, j int) bool {
			return path.Legs[i].Metres > path.Legs[j].Metres
		})
	default:
		fail(w, http.StatusBadRequest, "unknown-sort",
			"%q is not a way to sort the legs of a route", order)
		return
	}
	band, fare := tariff.Of(path.Metres)
	write(w, http.StatusOK, map[string]any{
		"from":       path.From,
		"to":         path.To,
		"metres":     path.Metres,
		"transfers":  path.Transfers(),
		"continuous": path.Continuous(),
		"operators":  path.Operators(),
		"band":       band,
		"fare":       cash(fare),
		"legs":       legs(path.Legs),
	})
}

type bandBody struct {
	Band   int    `json:"band"`
	UpTo   int    `json:"up_to_metres"`
	Open   bool   `json:"open_ended"`
	Fare   amount `json:"fare"`
	Poster string `json:"poster"`
}

func (s *Service) fares(w http.ResponseWriter, r *http.Request) {
	if raw := r.URL.Query().Get("metres"); raw != "" {
		metres, err := strconv.Atoi(raw)
		if err != nil || metres < 0 {
			fail(w, http.StatusBadRequest, "bad-distance", "%q is not a distance in metres", raw)
			return
		}
		band, fare := tariff.Of(metres)
		write(w, http.StatusOK, map[string]any{
			"metres": metres, "band": band, "fare": cash(fare),
			"gate": cash(tariff.GateCents),
		})
		return
	}
	table := tariff.Table()
	bands := make([]bandBody, 0, len(table))
	for i, band := range table {
		poster := fmt.Sprintf("up to %d m", band.UpToMetres)
		if band.UpToMetres == 0 {
			poster = "beyond the last band"
		}
		bands = append(bands, bandBody{
			Band: i + 1, UpTo: band.UpToMetres, Open: band.UpToMetres == 0,
			Fare: cash(band.Fare), Poster: poster,
		})
	}
	ladder := make([]map[string]any, 0, len(discount.Ladder()))
	for i, tier := range discount.Ladder() {
		ladder = append(ladder, map[string]any{
			"step": i + 1, "once_charged": cash(tier.AfterCents), "percent": tier.Percent,
		})
	}
	write(w, http.StatusOK, map[string]any{
		"gate":            cash(tariff.GateCents),
		"minimum":         cash(tariff.Minimum()),
		"maximum":         cash(tariff.Maximum()),
		"boundaries":      tariff.Boundaries(),
		"bands":           bands,
		"ladder":          ladder,
		"transfer_rebate": cash(discount.TransferCents),
		"transfer_most":   cash(discount.TransferMax),
	})
}

type tapRequest struct {
	Card    string `json:"card"`
	Station string `json:"station"`
	Kind    string `json:"kind"`
	At      string `json:"at"`
}

func (s *Service) taps(w http.ResponseWriter, r *http.Request) {
	var body tapRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad-body", "the tap does not read as JSON: %v", err)
		return
	}
	at, err := time.Parse(time.RFC3339, body.At)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad-time", "%q is not a time: %v", body.At, err)
		return
	}
	s.tap(w, journey.Tap{
		Card:    strings.TrimSpace(body.Card),
		Station: strings.ToUpper(strings.TrimSpace(body.Station)),
		Kind:    strings.ToLower(strings.TrimSpace(body.Kind)),
		At:      at,
	})
}

func (s *Service) tap(w http.ResponseWriter, tap journey.Tap) {
	if tap.Kind == journey.In {
		if err := s.register.TapIn(tap); err != nil {
			refuse(w, err)
			return
		}
		write(w, http.StatusAccepted, map[string]any{
			"status": "inside", "card": tap.Card, "station": tap.Station,
			"at": tap.At.Format(time.RFC3339),
		})
		return
	}
	trip, err := s.register.TapOut(tap)
	if err != nil {
		refuse(w, err)
		return
	}
	record, err := s.book.Post(trip)
	if err != nil {
		fail(w, http.StatusInternalServerError, "not-posted", "%v", err)
		return
	}
	write(w, http.StatusCreated, recordBody(record))
}

func refuse(w http.ResponseWriter, err error) {
	var problem *journey.Error
	if errors.As(err, &problem) {
		status := http.StatusUnprocessableEntity
		switch problem.Code {
		case journey.UnknownStation, journey.UnknownKind, journey.NoCard:
			status = http.StatusBadRequest
		case journey.AlreadyIn:
			status = http.StatusConflict
		}
		fail(w, status, problem.Code, "%s", problem.Message)
		return
	}
	fail(w, http.StatusInternalServerError, "refused", "%v", err)
}

type shareBody struct {
	Operator string `json:"operator"`
	Name     string `json:"name"`
	Account  string `json:"account"`
	Member   bool   `json:"settles_here"`
	Metres   int    `json:"metres"`
	Gate     amount `json:"gate"`
	Amount   amount `json:"amount"`
	Total    amount `json:"total"`
}

func shares(held []clearing.Share) []shareBody {
	out := make([]shareBody, 0, len(held))
	for _, share := range held {
		out = append(out, shareBody{
			Operator: share.Operator, Name: share.Name, Account: share.Account,
			Member: share.Member, Metres: share.Metres,
			Gate: cash(share.Gate), Amount: cash(share.Amount), Total: cash(share.Total()),
		})
	}
	return out
}

func recordBody(record ledger.Record) map[string]any {
	flags := record.Flags
	if flags == nil {
		flags = []string{}
	}
	return map[string]any{
		"seq":          record.Seq,
		"card":         record.Card,
		"from":         record.From,
		"to":           record.To,
		"in":           record.In.Format(time.RFC3339),
		"out":          record.Out.Format(time.RFC3339),
		"minutes":      record.Minutes,
		"metres":       record.Metres,
		"transfers":    record.Transfers,
		"flags":        flags,
		"full":         cash(record.Charge.Full),
		"rebate":       cash(record.Charge.Rebate),
		"percent":      record.Charge.Percent,
		"charged":      cash(record.Charge.Charged),
		"spent_before": cash(record.Charge.SpentBefore),
		"spent_after":  cash(record.Charge.SpentAfter),
		"shares":       shares(record.Shares),
	}
}

func (s *Service) journeys(w http.ResponseWriter, r *http.Request) {
	held := s.book.Records()
	out := make([]map[string]any, 0, len(held))
	for _, record := range held {
		out = append(out, recordBody(record))
	}
	write(w, http.StatusOK, map[string]any{"count": len(out), "journeys": out})
}

func (s *Service) card(w http.ResponseWriter, r *http.Request) {
	card := r.PathValue("card")
	var trips []map[string]any
	charged := money.Zero
	for _, record := range s.book.Records() {
		if record.Card != card {
			continue
		}
		charged += record.Charge.Charged
		trips = append(trips, recordBody(record))
	}
	if trips == nil {
		trips = []map[string]any{}
	}
	inside := map[string]any{"in": false}
	if held, ok := s.register.Open(card); ok {
		inside = map[string]any{
			"in": true, "station": held.Station, "at": held.At.Format(time.RFC3339),
		}
	}
	spent := s.book.Day().Spent(card)
	write(w, http.StatusOK, map[string]any{
		"card":     card,
		"inside":   inside,
		"count":    len(trips),
		"charged":  cash(charged),
		"spent":    cash(spent),
		"agrees":   charged == spent,
		"journeys": trips,
	})
}

func operatorTotals(held []ledger.OperatorTotal) []map[string]any {
	out := make([]map[string]any, 0, len(held))
	for _, total := range held {
		out = append(out, map[string]any{
			"operator":     total.Operator,
			"name":         total.Name,
			"account":      total.Account,
			"settles_here": total.Member,
			"journeys":     total.Journeys,
			"metres":       total.Metres,
			"gate":         cash(total.Gate),
			"amount":       cash(total.Amount),
			"total":        cash(total.Total()),
		})
	}
	return out
}

func (s *Service) clearing(w http.ResponseWriter, r *http.Request) {
	totals := s.book.Clearing()
	distributed := money.Zero
	for _, total := range totals {
		distributed += total.Total()
	}
	write(w, http.StatusOK, map[string]any{
		"journeys":    s.book.Count(),
		"charged":     cash(s.book.Charged()),
		"distributed": cash(distributed),
		"operators":   operatorTotals(totals),
	})
}

func (s *Service) reconciliation(w http.ResponseWriter, r *http.Request) {
	report := s.book.Reconcile()
	cards := make([]map[string]any, 0, len(report.Cards))
	for _, card := range report.Cards {
		cards = append(cards, map[string]any{
			"card": card.Card, "journeys": card.Journeys,
			"charged": cash(card.Charged), "ladder": cash(card.Spent),
			"agrees": card.Agrees,
		})
	}
	write(w, http.StatusOK, map[string]any{
		"journeys":    report.Journeys,
		"charged":     cash(report.Charged),
		"distributed": cash(report.Distributed),
		"difference":  cash(report.Difference),
		"balanced":    report.Balanced,
		"cards_agree": report.CardsAgree,
		"operators":   operatorTotals(report.Operators),
		"cards":       cards,
	})
}

func (s *Service) scenarios(w http.ResponseWriter, r *http.Request) {
	held := scenario.All()
	out := make([]map[string]any, 0, len(held))
	for _, one := range held {
		out = append(out, map[string]any{
			"name": one.Name, "about": one.About, "taps": len(one.Steps),
		})
	}
	write(w, http.StatusOK, map[string]any{"count": len(out), "scenarios": out})
}

func (s *Service) runScenario(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	one, ok := scenario.Of(name)
	if !ok {
		fail(w, http.StatusNotFound, "no-such-scenario",
			"%q is not one of %s", name, strings.Join(scenario.Names(), ", "))
		return
	}
	results := make([]map[string]any, 0, len(one.Steps))
	for i, step := range one.Steps {
		at, err := step.When()
		if err != nil {
			fail(w, http.StatusInternalServerError, "bad-scenario", "%v", err)
			return
		}
		tap := journey.Tap{Card: step.Card, Station: step.Station, Kind: step.Kind, At: at}
		result := map[string]any{
			"step": i + 1, "card": tap.Card, "station": tap.Station,
			"kind": tap.Kind, "at": step.At,
		}
		if tap.Kind == journey.In {
			if err := s.register.TapIn(tap); err != nil {
				result["refused"] = errorBody(err)
			} else {
				result["status"] = "inside"
			}
			results = append(results, result)
			continue
		}
		trip, err := s.register.TapOut(tap)
		if err != nil {
			result["refused"] = errorBody(err)
			results = append(results, result)
			continue
		}
		record, err := s.book.Post(trip)
		if err != nil {
			result["refused"] = failure{Code: "not-posted", Message: err.Error()}
			results = append(results, result)
			continue
		}
		result["journey"] = recordBody(record)
		results = append(results, result)
	}
	write(w, http.StatusOK, map[string]any{
		"name": one.Name, "about": one.About, "steps": results,
	})
}

func errorBody(err error) failure {
	var problem *journey.Error
	if errors.As(err, &problem) {
		return failure{Code: problem.Code, Message: problem.Message}
	}
	return failure{Code: "refused", Message: err.Error()}
}

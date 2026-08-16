// Package cli is the command line around the fare service.
//
// The service itself only speaks HTTP, and that is deliberate, but a fare system
// has to be readable without a socket: a settlement clerk wants the day's books as
// a table, and a release check wants to replay a sequence of taps and read the
// answers. Every command here goes through exactly the code the running service
// goes through.
package cli

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"farecut/internal/api"
	"farecut/internal/clearing"
	"farecut/internal/journey"
	"farecut/internal/ledger"
	"farecut/internal/network"
	"farecut/internal/scenario"
	"farecut/internal/tariff"
)

// Scheme is the settlement agreement this deployment runs under. The airport
// concession is on the map but bills the authority directly, so it is not a party
// to it.
func Scheme() *clearing.Scheme {
	return clearing.NewScheme(
		clearing.Party{Code: "MTC", Name: network.OperatorNames["MTC"], Account: "MTC-0001"},
		clearing.Party{Code: "NRL", Name: network.OperatorNames["NRL"], Account: "NRL-0044"},
		clearing.Party{Code: "HSL", Name: network.OperatorNames["HSL"], Account: "HSL-0107"},
	)
}

const usage = `farecut is the fare and settlement service for the city network.

  farecut serve   [-addr :8080]              run the HTTP service
  farecut health                             ask the service how it is
  farecut stations                           list the stations
  farecut lines                              list the lines
  farecut fares   [-metres N]                the fare poster, or one distance
  farecut routes  -from CODE -to CODE [-sort travel|operator|distance]
  farecut scenarios                          list the built-in tap sequences
  farecut report  -scenario NAME [-scenario NAME ...]
                                             replay sequences and print the books
  farecut run     -scenario NAME [-first PATH] [-then PATH]
                                             replay a sequence over HTTP and print the JSON
  farecut request -method GET -path /v1/... [-body JSON]
                                             serve one request and print the JSON
`

type list []string

func (l *list) String() string { return strings.Join(*l, ",") }

func (l *list) Set(value string) error {
	*l = append(*l, value)
	return nil
}

// Run carries out one command.
func Run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errOut, usage)
		return 2
	}
	net := network.City()
	scheme := Scheme()
	service := api.New(net, scheme)
	handler := service.Handler()

	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	case "serve":
		return serve(args[1:], out, errOut, handler)
	case "health":
		return get(handler, "/v1/health", out, errOut)
	case "stations":
		return get(handler, "/v1/stations", out, errOut)
	case "lines":
		return get(handler, "/v1/lines", out, errOut)
	case "fares":
		return fares(args[1:], out, errOut, handler)
	case "routes":
		return routes(args[1:], out, errOut, handler)
	case "scenarios":
		fmt.Fprint(out, scenario.Render())
		return 0
	case "report":
		return report(args[1:], out, errOut, net, scheme)
	case "run":
		return run(args[1:], out, errOut, handler)
	case "request":
		return request(args[1:], out, errOut, handler)
	default:
		fmt.Fprintf(errOut, "farecut: %q is not a command\n\n%s", args[0], usage)
		return 2
	}
}

func serve(args []string, out, errOut io.Writer, handler http.Handler) int {
	set := flag.NewFlagSet("serve", flag.ContinueOnError)
	set.SetOutput(errOut)
	addr := set.String("addr", ":8080", "address to listen on")
	if err := set.Parse(args); err != nil {
		return 2
	}
	fmt.Fprintf(out, "farecut listening on %s\n", *addr)
	fmt.Fprintf(out, "the service has no authentication of its own and is meant to sit behind a gateway\n")
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil {
		fmt.Fprintf(errOut, "farecut: %v\n", err)
		return 1
	}
	return 0
}

func get(handler http.Handler, path string, out, errOut io.Writer) int {
	return call(handler, "GET", path, "", out, errOut)
}

func call(handler http.Handler, method, path, body string, out, errOut io.Writer) int {
	result, err := api.Call(handler, method, path, body)
	if err != nil {
		fmt.Fprintf(errOut, "farecut: %v\n", err)
		return 1
	}
	fmt.Fprint(out, result.Body)
	if result.Status >= 500 {
		return 1
	}
	if result.Status >= 400 {
		return 2
	}
	return 0
}

func fares(args []string, out, errOut io.Writer, handler http.Handler) int {
	set := flag.NewFlagSet("fares", flag.ContinueOnError)
	set.SetOutput(errOut)
	metres := set.Int("metres", -1, "a distance to price, in metres")
	text := set.Bool("poster", false, "print the fare poster as text")
	if err := set.Parse(args); err != nil {
		return 2
	}
	if *text {
		fmt.Fprint(out, tariff.Render())
		return 0
	}
	if *metres >= 0 {
		return get(handler, fmt.Sprintf("/v1/fares?metres=%d", *metres), out, errOut)
	}
	return get(handler, "/v1/fares", out, errOut)
}

func routes(args []string, out, errOut io.Writer, handler http.Handler) int {
	set := flag.NewFlagSet("routes", flag.ContinueOnError)
	set.SetOutput(errOut)
	from := set.String("from", "", "station code the passenger entered at")
	to := set.String("to", "", "station code the passenger left at")
	order := set.String("sort", "", "travel, operator or distance")
	again := set.Bool("again", false, "ask a second time, in travel order, and print both")
	if err := set.Parse(args); err != nil {
		return 2
	}
	if *from == "" || *to == "" {
		fmt.Fprintf(errOut, "farecut: routes needs -from and -to\n")
		return 2
	}
	path := fmt.Sprintf("/v1/routes?from=%s&to=%s", strings.ToUpper(*from), strings.ToUpper(*to))
	if *order != "" {
		path += "&sort=" + *order
	}
	code := get(handler, path, out, errOut)
	if !*again {
		return code
	}
	fmt.Fprintf(out, "-- asked again, in travel order --\n")
	return get(handler, fmt.Sprintf("/v1/routes?from=%s&to=%s",
		strings.ToUpper(*from), strings.ToUpper(*to)), out, errOut)
}

func run(args []string, out, errOut io.Writer, handler http.Handler) int {
	set := flag.NewFlagSet("run", flag.ContinueOnError)
	set.SetOutput(errOut)
	name := set.String("scenario", "", "name of a built-in tap sequence")
	first := set.String("first", "", "a path to ask for before the sequence runs")
	then := set.String("then", "", "a path to ask for once the sequence has run")
	if err := set.Parse(args); err != nil {
		return 2
	}
	if *name == "" {
		fmt.Fprintf(errOut, "farecut: run needs -scenario\n")
		return 2
	}
	if *first != "" {
		fmt.Fprintf(out, "-- %s --\n", *first)
		if code := get(handler, *first, out, errOut); code != 0 {
			return code
		}
	}
	code := call(handler, "POST", "/v1/scenarios/"+*name, "", out, errOut)
	if code != 0 || *then == "" {
		return code
	}
	fmt.Fprintf(out, "-- %s --\n", *then)
	return get(handler, *then, out, errOut)
}

func request(args []string, out, errOut io.Writer, handler http.Handler) int {
	set := flag.NewFlagSet("request", flag.ContinueOnError)
	set.SetOutput(errOut)
	method := set.String("method", "GET", "HTTP method")
	path := set.String("path", "", "path to ask for, starting with a slash")
	body := set.String("body", "", "request body")
	if err := set.Parse(args); err != nil {
		return 2
	}
	if *path == "" {
		fmt.Fprintf(errOut, "farecut: request needs -path\n")
		return 2
	}
	return call(handler, *method, *path, *body, out, errOut)
}

func report(args []string, out, errOut io.Writer, net *network.Network, scheme *clearing.Scheme) int {
	set := flag.NewFlagSet("report", flag.ContinueOnError)
	set.SetOutput(errOut)
	var names list
	set.Var(&names, "scenario", "name of a built-in tap sequence, repeatable")
	if err := set.Parse(args); err != nil {
		return 2
	}
	if len(names) == 0 {
		fmt.Fprintf(errOut, "farecut: report needs at least one -scenario\n")
		return 2
	}
	register := journey.NewRegister(net)
	book := ledger.New(net, scheme)
	refused := 0
	for _, name := range names {
		one, ok := scenario.Of(name)
		if !ok {
			fmt.Fprintf(errOut, "farecut: %q is not one of %s\n", name, strings.Join(scenario.Names(), ", "))
			return 2
		}
		fmt.Fprintf(out, "scenario %s: %s\n", one.Name, one.About)
		for i, step := range one.Steps {
			at, err := step.When()
			if err != nil {
				fmt.Fprintf(errOut, "farecut: %v\n", err)
				return 1
			}
			tap := journey.Tap{Card: step.Card, Station: step.Station, Kind: step.Kind, At: at}
			if tap.Kind == journey.In {
				if err := register.TapIn(tap); err != nil {
					fmt.Fprintf(out, "  %2d refused %s %s in: %v\n", i+1, tap.Card, tap.Station, err)
					refused++
					continue
				}
				fmt.Fprintf(out, "  %2d in      %s %s at %s\n", i+1, tap.Card, tap.Station, step.At)
				continue
			}
			trip, err := register.TapOut(tap)
			if err != nil {
				fmt.Fprintf(out, "  %2d refused %s %s out: %v\n", i+1, tap.Card, tap.Station, err)
				refused++
				continue
			}
			record, err := book.Post(trip)
			if err != nil {
				fmt.Fprintf(out, "  %2d refused %s %s out: %v\n", i+1, tap.Card, tap.Station, err)
				refused++
				continue
			}
			fmt.Fprintf(out, "  %2d out     %s %s-%s %d m %d transfers %s\n",
				i+1, record.Card, record.From, record.To, record.Metres, record.Transfers, record.Charge)
			for _, share := range record.Shares {
				account := share.Account
				if account == "" {
					account = "settles elsewhere"
				}
				fmt.Fprintf(out, "        %-4s %-28s %-18s %6d m gate %s share %s\n",
					share.Operator, share.Name, account, share.Metres, share.Gate, share.Amount)
			}
		}
	}
	fmt.Fprint(out, ledger.Render(book.Reconcile()))
	held := book.Reconcile()
	if !held.Balanced || !held.CardsAgree {
		return 1
	}
	if refused > 0 {
		return 2
	}
	return 0
}

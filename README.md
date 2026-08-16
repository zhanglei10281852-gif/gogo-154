# Farecut

Farecut prices journeys on a city rail network and splits the money between the
operators that carried the passenger. It is a plain Go service with no
dependencies outside the standard library and no network access of its own.

Three things happen to every journey:

1. **The route.** A fare depends on distance, and the money has to be split by
   who carried the passenger, so the service works out the way a passenger is
   taken to have travelled: the shortest route by distance, with a walking
   allowance charged against every change of line so the route does not zigzag to
   save a few metres.
2. **The fare.** The distance is priced off a banded poster, a handling fee is
   kept by the gates the passenger entered through, a transfer rebate comes off a
   journey carried by more than one operator, and a daily ladder puts a soft cap
   on a heavy day.
3. **The split.** What the passenger actually paid is divided in proportion to
   the distance each operator carried them. Shares are whole cents, rounded down,
   with the remainder handed to the largest share, so the split always adds back
   up to what was paid. That is the invariant the day-end books are checked
   against.

## Layout

| package             | what it owns                                                        |
| ------------------- | ------------------------------------------------------------------- |
| `internal/money`    | amounts in whole cents, percentages, proportional shares            |
| `internal/network`  | the line map, the shortest route, the legs of a journey             |
| `internal/tariff`   | the banded fare poster and the gate handling fee                    |
| `internal/journey`  | pairing taps into journeys, and refusing the pairs that do not work |
| `internal/discount` | the transfer rebate and the daily ladder                            |
| `internal/clearing` | splitting a fare between operators, and who settles here            |
| `internal/ledger`   | the day's books and the day-end reconciliation                      |
| `internal/scenario` | the tap sequences the service ships with                            |
| `internal/api`      | the HTTP endpoints, and an in-process caller for offline checks     |
| `internal/cli`      | the command line around the service                                 |

## Running it

```
go build -o farecut ./cmd/farecut
./farecut serve -addr :8080
```

The service holds the day in memory, speaks plain HTTP and has **no
authentication of its own**. It is meant to run behind a gateway that terminates
TLS and authenticates the gate estate; do not expose it directly.

## Endpoints

```
GET  /v1/health
GET  /v1/stations
GET  /v1/lines
GET  /v1/routes?from=WGT&to=FER[&sort=travel|operator|distance]
GET  /v1/fares[?metres=13900]
POST /v1/taps                      {"card":"C-1","station":"WGT","kind":"in","at":"2026-08-17T07:42:00Z"}
GET  /v1/journeys
GET  /v1/cards/{card}
GET  /v1/clearing
GET  /v1/reconciliation
GET  /v1/scenarios
POST /v1/scenarios/{name}
```

## Reading it without a socket

Every command below goes through exactly the handler the running service uses.

```
farecut routes  -from WGT -to FER
farecut fares   -metres 13900
farecut report  -scenario commute -scenario harbour
farecut run     -scenario commute -then /v1/reconciliation
farecut request -method POST -path /v1/taps -body '{"card":"C-1", ...}'
```

`report` replays a tap sequence and prints the books as a table, ending with the
day-end check. It exits 0 when the books balance, 1 when they do not, and 2 when
a tap was refused.

## The network

Five lines, four operators, six interchanges. The airport express is on the map
but runs under concession: it appears in every split with its share worked out
the same way, and with no settlement account against it, because it bills the
authority directly.

## Container

```
docker build -t farecut .
docker run --rm -p 8080:8080 farecut
docker run --rm farecut report -scenario commute
```

The image is built from `golang:1.22` and shipped `FROM scratch` with a single
static binary, running as an unprivileged user.

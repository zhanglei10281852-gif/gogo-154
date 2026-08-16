package cli

import (
	"bytes"
	"strings"
	"testing"
)

func shell(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestUsageAndUnknownCommands(t *testing.T) {
	code, _, errOut := shell(t)
	if code != 2 || !strings.Contains(errOut, "farecut serve") {
		t.Fatalf("no command gave %d and %q", code, errOut)
	}
	code, out, _ := shell(t, "help")
	if code != 0 || !strings.Contains(out, "farecut request") {
		t.Fatalf("help gave %d and %q", code, out)
	}
	code, _, errOut = shell(t, "sideways")
	if code != 2 || !strings.Contains(errOut, "is not a command") {
		t.Fatalf("an unknown command gave %d and %q", code, errOut)
	}
}

func TestSchemeLeavesTheConcessionOut(t *testing.T) {
	s := Scheme()
	for _, code := range []string{"MTC", "NRL", "HSL"} {
		if !s.Member(code) {
			t.Fatalf("%s should settle through the scheme", code)
		}
	}
	if s.Member("APX") {
		t.Fatalf("the airport concession should not settle through the scheme")
	}
}

func TestHealthStationsAndLines(t *testing.T) {
	for _, command := range []struct {
		args []string
		want string
	}{
		{[]string{"health"}, `"status": "ok"`},
		{[]string{"stations"}, `"code": "WGT"`},
		{[]string{"lines"}, `"code": "L4"`},
		{[]string{"scenarios"}, "commute"},
	} {
		code, out, errOut := shell(t, command.args...)
		if code != 0 {
			t.Fatalf("%v gave %d: %s", command.args, code, errOut)
		}
		if !strings.Contains(out, command.want) {
			t.Fatalf("%v said nothing about %q:\n%s", command.args, command.want, out)
		}
	}
}

func TestFares(t *testing.T) {
	code, out, errOut := shell(t, "fares", "-poster")
	if code != 0 {
		t.Fatalf("the poster gave %d: %s", code, errOut)
	}
	if !strings.Contains(out, "up to 4000 m") {
		t.Fatalf("the poster reads:\n%s", out)
	}
	code, out, errOut = shell(t, "fares", "-metres", "13900")
	if code != 0 {
		t.Fatalf("fares gave %d: %s", code, errOut)
	}
	if !strings.Contains(out, `"cents": 400`) || !strings.Contains(out, `"band": 3`) {
		t.Fatalf("13900 m reads:\n%s", out)
	}
}

func TestRoutes(t *testing.T) {
	code, out, errOut := shell(t, "routes", "-from", "wgt", "-to", "fer")
	if code != 0 {
		t.Fatalf("routes gave %d: %s", code, errOut)
	}
	for _, want := range []string{`"metres": 19100`, `"continuous": true`, `"operator": "NRL"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("the route says nothing about %q:\n%s", want, out)
		}
	}
	code, _, errOut = shell(t, "routes", "-from", "wgt")
	if code != 2 || !strings.Contains(errOut, "needs -from and -to") {
		t.Fatalf("a half-written route gave %d and %q", code, errOut)
	}
	code, out, _ = shell(t, "routes", "-from", "wgt", "-to", "zzz")
	if code != 2 {
		t.Fatalf("an unknown station gave %d:\n%s", code, out)
	}
}

func TestReportOnASingleOperatorDay(t *testing.T) {
	code, out, errOut := shell(t, "report", "-scenario", "commute")
	if code != 0 {
		t.Fatalf("the report gave %d: %s\n%s", code, errOut, out)
	}
	for _, want := range []string{
		"scenario commute",
		"C-1001 WGT-LKS 13900 m",
		"charged 4.00",
		"Meridian Transit Company",
		"2 journeys, charged 8.00, distributed 8.00, difference 0.00",
		"the books balance",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, out)
		}
	}
}

func TestReportOnARefusedTap(t *testing.T) {
	code, out, _ := shell(t, "report", "-scenario", "stranded")
	if code != 2 {
		t.Fatalf("a refused tap gave %d:\n%s", code, out)
	}
	if !strings.Contains(out, "refused C-4004 CEN out: no-entry") {
		t.Fatalf("the report reads:\n%s", out)
	}
	if !strings.Contains(out, "0 journeys") {
		t.Fatalf("the report reads:\n%s", out)
	}
}

func TestReportNeedsAKnownScenario(t *testing.T) {
	code, _, errOut := shell(t, "report")
	if code != 2 || !strings.Contains(errOut, "needs at least one -scenario") {
		t.Fatalf("no scenario gave %d and %q", code, errOut)
	}
	code, _, errOut = shell(t, "report", "-scenario", "nothing")
	if code != 2 || !strings.Contains(errOut, "is not one of") {
		t.Fatalf("an unknown scenario gave %d and %q", code, errOut)
	}
}

func TestRunAndThen(t *testing.T) {
	code, out, errOut := shell(t, "run", "-scenario", "commute", "-then", "/v1/reconciliation")
	if code != 0 {
		t.Fatalf("the run gave %d: %s", code, errOut)
	}
	if !strings.Contains(out, `"name": "commute"`) {
		t.Fatalf("the run reads:\n%s", out)
	}
	if !strings.Contains(out, "-- /v1/reconciliation --") {
		t.Fatalf("the run did not ask again:\n%s", out)
	}
	if !strings.Contains(out, `"balanced": true`) || !strings.Contains(out, `"cards_agree": true`) {
		t.Fatalf("the books do not balance:\n%s", out)
	}
	code, out, errOut = shell(t, "run", "-scenario", "commute", "-first", "/v1/health")
	if code != 0 {
		t.Fatalf("the run gave %d: %s", code, errOut)
	}
	if !strings.Contains(out, "-- /v1/health --") || !strings.Contains(out, `"status": "ok"`) {
		t.Fatalf("the run did not ask first:\n%s", out)
	}
	code, _, errOut = shell(t, "run")
	if code != 2 || !strings.Contains(errOut, "needs -scenario") {
		t.Fatalf("no scenario gave %d and %q", code, errOut)
	}
}

func TestRequest(t *testing.T) {
	code, out, errOut := shell(t, "request", "-path", "/v1/health")
	if code != 0 {
		t.Fatalf("the request gave %d: %s", code, errOut)
	}
	if !strings.Contains(out, `"status": "ok"`) {
		t.Fatalf("the request reads:\n%s", out)
	}
	code, out, _ = shell(t, "request", "-method", "POST", "-path", "/v1/taps",
		`{"card":"C-1","station":"WGT","kind":"in","at":"2026-08-17T07:42:00Z"}`)
	if code != 2 {
		t.Fatalf("a body has to be given with -body, got %d:\n%s", code, out)
	}
	code, out, errOut = shell(t, "request", "-method", "POST", "-path", "/v1/taps",
		"-body", `{"card":"C-1","station":"WGT","kind":"in","at":"2026-08-17T07:42:00Z"}`)
	if code != 0 {
		t.Fatalf("the tap gave %d: %s\n%s", code, errOut, out)
	}
	if !strings.Contains(out, `"status": "inside"`) {
		t.Fatalf("the tap reads:\n%s", out)
	}
	code, _, errOut = shell(t, "request")
	if code != 2 || !strings.Contains(errOut, "needs -path") {
		t.Fatalf("no path gave %d and %q", code, errOut)
	}
}

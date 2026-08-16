package scenario

import (
	"strings"
	"testing"
)

func TestEveryScenarioReads(t *testing.T) {
	all := All()
	if len(all) < 5 {
		t.Fatalf("the service ships %d scenarios", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i].Name <= all[i-1].Name {
			t.Fatalf("the scenarios come out as %s then %s", all[i-1].Name, all[i].Name)
		}
	}
	for _, one := range all {
		if one.Name == "" || one.About == "" || len(one.Steps) == 0 {
			t.Fatalf("scenario %q is %+v", one.Name, one)
		}
		last := ""
		for _, step := range one.Steps {
			if step.Card == "" || step.Station == "" {
				t.Fatalf("%s has a step %+v", one.Name, step)
			}
			if step.Kind != "in" && step.Kind != "out" {
				t.Fatalf("%s has a step of kind %q", one.Name, step.Kind)
			}
			at, err := step.When()
			if err != nil {
				t.Fatalf("%s: %v", one.Name, err)
			}
			if at.IsZero() {
				t.Fatalf("%s has a step at no time", one.Name)
			}
			if last != "" && step.At < last {
				t.Fatalf("%s runs backwards: %s then %s", one.Name, last, step.At)
			}
			last = step.At
		}
	}
}

func TestOfAndNames(t *testing.T) {
	names := Names()
	if len(names) != len(All()) {
		t.Fatalf("%d names for %d scenarios", len(names), len(All()))
	}
	for _, name := range names {
		if _, ok := Of(name); !ok {
			t.Fatalf("%q is listed but cannot be looked up", name)
		}
	}
	if _, ok := Of(" COMMUTE "); !ok {
		t.Fatalf("a name is looked up without regard to case or spacing")
	}
	if _, ok := Of("nothing"); ok {
		t.Fatalf("nothing is not a scenario")
	}
}

func TestScenariosAreTheCallersCopy(t *testing.T) {
	all := All()
	all[0].Name = "CHANGED"
	all[0].Steps[0].Card = "CHANGED"
	fresh := All()
	if fresh[0].Name == "CHANGED" || fresh[0].Steps[0].Card == "CHANGED" {
		t.Fatalf("writing into the list changed the scenarios")
	}
}

func TestStepRefusesABadTime(t *testing.T) {
	if _, err := (Step{At: "half past nine"}).When(); err == nil {
		t.Fatalf("half past nine is not a time")
	}
}

func TestRenderListsTheScenarios(t *testing.T) {
	drawn := Render()
	for _, name := range Names() {
		if !strings.Contains(drawn, name) {
			t.Fatalf("the list says nothing about %q:\n%s", name, drawn)
		}
	}
}

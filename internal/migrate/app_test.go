package migrate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplicationGate(t *testing.T) {
	root, command := fixture(t)
	plan := appPlan{
		Version: 1, App: "website",
		Units: []appUnit{
			{ID: "api", Manifest: "checks/api.json"},
			{ID: "ui", Manifest: "checks/ui.json", DependsOn: []string{"api"}},
		},
		Integration: appUnit{ID: "full", Manifest: "checks/full.json"},
	}
	writeJSON(t, root, DefaultPlan, plan)
	for _, unit := range plan.Units {
		m := fixtureSpec(command("quiet"), command("quiet"))
		m.Unit = unit.ID
		writeJSON(t, root, unit.Manifest, m)
	}
	inspect := func() AppStatus {
		t.Helper()
		report, err := InspectApp(t.Context(), root, "")
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	if got := inspect(); got.Ready || got.Next != "api" || got.Integration.State != "missing-manifest" || got.ExitCode() != 2 {
		t.Fatalf("unexpected initial status: %+v", got)
	}
	if _, err := CaptureApp(t.Context(), root, "", "baseline"); err == nil || !strings.Contains(err.Error(), "missing manifest") {
		t.Fatalf("missing integration error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, evidenceDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("capture ran before app preflight: %v", err)
	}

	integration := fixtureSpec(command("quiet"), command("different"))
	integration.Unit = plan.Integration.ID
	writeJSON(t, root, plan.Integration.Manifest, integration)
	report, err := VerifyApp(t.Context(), root, DefaultPlan)
	if err != nil || report.Ready || report.ExitCode() != 1 || report.Next != "full" || report.Integration.Comparison == nil {
		t.Fatalf("expected a measured integration mismatch: %+v (%v)", report, err)
	}
	integration.Cases[0].Candidate = integration.Cases[0].Baseline
	writeJSON(t, root, plan.Integration.Manifest, integration)
	if got := inspect(); got.Ready || got.Next != "full" || got.ExitCode() != 2 {
		t.Fatalf("expected stale evidence: %+v", got)
	}
	report, err = VerifyApp(t.Context(), root, DefaultPlan)
	if err != nil || !report.Ready || report.ExitCode() != 0 || report.Next != "" {
		t.Fatalf("expected all checks to pass: %+v (%v)", report, err)
	}
}

func TestAppPlanRejectsUnboundOrMisorderedUnits(t *testing.T) {
	root, command := fixture(t)
	m := fixtureSpec(command("quiet"), command("quiet"))
	writeJSON(t, root, "api.json", m)
	for _, test := range []struct {
		name string
		edit func(*appPlan)
		want string
	}{
		{"mismatched ID", func(*appPlan) {}, "must match the unit"},
		{"forward dependency", func(p *appPlan) { p.Units[0].DependsOn = []string{"full"} }, "earlier unit"},
		{"escaping path", func(p *appPlan) { p.Units[0].Manifest = "../api.json" }, "must stay within"},
		{"missing integration", func(p *appPlan) { p.Integration = appUnit{} }, "invalid or repeated"},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan := appPlan{Version: 1, App: "site", Units: []appUnit{{ID: "api", Manifest: "api.json"}}, Integration: appUnit{ID: "full", Manifest: "full.json"}}
			if test.name == "missing integration" {
				plan.Units[0].Manifest = "future.json"
			}
			test.edit(&plan)
			writeJSON(t, root, DefaultPlan, plan)
			if _, err := InspectApp(t.Context(), root, ""); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

package migrate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultPlan = "migration-app.json"

const (
	maxPlanBytes = 256 << 10
	maxAppUnits  = 256
)

type appPlan struct {
	Version     int       `json:"version"`
	App         string    `json:"app"`
	Units       []appUnit `json:"units"`
	Integration appUnit   `json:"integration"`
}

type appUnit struct {
	ID        string   `json:"id"`
	Manifest  string   `json:"manifest"`
	DependsOn []string `json:"depends_on,omitempty"`
}

type loadedUnit struct {
	appUnit
	manifest manifest
	hash     string
	missing  bool
}

type loadedApp struct {
	name, path, hash string
	units            []loadedUnit
}

type AppUnitStatus struct {
	ID         string      `json:"id"`
	Manifest   string      `json:"manifest"`
	DependsOn  []string    `json:"depends_on,omitempty"`
	State      string      `json:"state"`
	Detail     string      `json:"detail,omitempty"`
	Comparison *Comparison `json:"comparison,omitempty"`
}

type AppStatus struct {
	App         string          `json:"app"`
	Ready       bool            `json:"ready"`
	Next        string          `json:"next,omitempty"`
	Units       []AppUnitStatus `json:"units"`
	Integration AppUnitStatus   `json:"integration"`
}

// ExitCode distinguishes measured differences from incomplete or invalid verification.
func (s AppStatus) ExitCode() int {
	code := unitExitCode(s.Integration.State)
	for _, unit := range s.Units {
		code = max(code, unitExitCode(unit.State))
	}
	return code
}

func unitExitCode(state string) int {
	switch state {
	case "ready":
		return 0
	case "mismatch":
		return 1
	default:
		return 2
	}
}

type AppCapture struct {
	App      string          `json:"app"`
	Side     string          `json:"side"`
	Captures []CaptureResult `json:"captures"`
}

// InspectApp checks recorded evidence without executing project commands.
func InspectApp(ctx context.Context, root, path string) (AppStatus, error) {
	project, app, err := openApp(ctx, root, path)
	if err != nil {
		return AppStatus{}, err
	}
	defer project.Close()
	return app.status(ctx, project)
}

// CaptureApp captures one side of every declared unit and its integration check.
func CaptureApp(ctx context.Context, root, path, side string) (AppCapture, error) {
	if err := validateSide(side); err != nil {
		return AppCapture{}, err
	}
	project, app, err := openApp(ctx, root, path)
	if err != nil {
		return AppCapture{}, err
	}
	defer project.Close()
	return app.capture(ctx, project, side)
}

// VerifyApp records both sides from scratch and checks all units and integration.
func VerifyApp(ctx context.Context, root, path string) (AppStatus, error) {
	project, app, err := openApp(ctx, root, path)
	if err != nil {
		return AppStatus{}, err
	}
	defer project.Close()
	for _, side := range []string{"baseline", "candidate"} {
		if _, err := app.capture(ctx, project, side); err != nil {
			return AppStatus{}, err
		}
	}
	return app.status(ctx, project)
}

func openApp(ctx context.Context, root, path string) (*os.Root, loadedApp, error) {
	if err := ctx.Err(); err != nil {
		return nil, loadedApp{}, err
	}
	project, err := openProject(root)
	if err != nil {
		return nil, loadedApp{}, fmt.Errorf("project root: %w", err)
	}
	app, err := loadApp(project, cmp.Or(path, DefaultPlan))
	if err != nil {
		project.Close()
		return nil, loadedApp{}, err
	}
	return project, app, nil
}

func loadApp(project *os.Root, path string) (loadedApp, error) {
	path, err := localPath(path)
	if err != nil {
		return loadedApp{}, fmt.Errorf("app plan: %w", err)
	}
	data, err := readRegular(project, path, maxPlanBytes)
	if err != nil {
		return loadedApp{}, fmt.Errorf("app plan %q: %w", path, err)
	}
	var plan appPlan
	if err := decodeStrict(data, &plan); err != nil {
		return loadedApp{}, fmt.Errorf("app plan %q: %w", path, err)
	}
	if plan.Version != 1 || !validID(plan.App) || len(plan.Units) == 0 || len(plan.Units) > maxAppUnits {
		return loadedApp{}, fmt.Errorf("app plan must use version 1, a valid app ID, and 1 to %d units", maxAppUnits)
	}
	if len(plan.Integration.DependsOn) != 0 {
		return loadedApp{}, errors.New("integration already depends on every unit")
	}

	app := loadedApp{name: plan.App, path: path, hash: digest(data), units: make([]loadedUnit, 0, len(plan.Units)+1)}
	ids := make(map[string]bool, len(plan.Units)+1)
	paths := make(map[string]bool, len(plan.Units)+1)
	for _, unit := range append(plan.Units, plan.Integration) {
		if !validID(unit.ID) || ids[unit.ID] {
			return loadedApp{}, fmt.Errorf("invalid or repeated app unit ID %q", unit.ID)
		}
		dependencies := make(map[string]bool, len(unit.DependsOn))
		for _, dependency := range unit.DependsOn {
			if !ids[dependency] || dependencies[dependency] {
				return loadedApp{}, fmt.Errorf("unit %q dependency %q must be unique and refer to an earlier unit", unit.ID, dependency)
			}
			dependencies[dependency] = true
		}

		name, err := localPath(unit.Manifest)
		if err != nil {
			return loadedApp{}, fmt.Errorf("unit %q manifest: %w", unit.ID, err)
		}
		if paths[name] || name == path {
			return loadedApp{}, fmt.Errorf("unit %q reuses manifest %q", unit.ID, name)
		}
		unit.Manifest = filepath.ToSlash(name)
		m, hash, err := loadManifest(project, unit.Manifest)
		missing := errors.Is(err, os.ErrNotExist)
		if err != nil && !missing {
			return loadedApp{}, fmt.Errorf("unit %q: %w", unit.ID, err)
		}
		if !missing && m.Unit != unit.ID {
			return loadedApp{}, fmt.Errorf("unit %q must match the unit in manifest %q (got %q)", unit.ID, unit.Manifest, m.Unit)
		}

		ids[unit.ID], paths[name] = true, true
		app.units = append(app.units, loadedUnit{appUnit: unit, manifest: m, hash: hash, missing: missing})
	}
	return app, nil
}

func (a loadedApp) checkPlan(project *os.Root) error {
	data, err := readRegular(project, a.path, maxPlanBytes)
	if err != nil {
		return fmt.Errorf("app plan %q: %w", a.path, err)
	}
	if digest(data) != a.hash {
		return fmt.Errorf("app plan %q changed during verification", a.path)
	}
	return nil
}

func (a loadedApp) capture(ctx context.Context, project *os.Root, side string) (AppCapture, error) {
	// Reject incomplete or changed plans before executing any case.
	for _, unit := range a.units {
		if unit.missing {
			return AppCapture{}, fmt.Errorf("unit %q is missing manifest %q", unit.ID, unit.Manifest)
		}
		if err := verifyManifest(project, unit.Manifest, unit.hash); err != nil {
			return AppCapture{}, fmt.Errorf("unit %q: %w", unit.ID, err)
		}
	}
	result := AppCapture{App: a.name, Side: side, Captures: make([]CaptureResult, 0, len(a.units))}
	for _, unit := range a.units {
		if err := a.checkPlan(project); err != nil {
			return AppCapture{}, err
		}
		capture, err := captureManifest(ctx, project, unit.Manifest, unit.manifest, unit.hash, side)
		if err != nil {
			return AppCapture{}, fmt.Errorf("unit %q %s: %w", unit.ID, side, err)
		}
		result.Captures = append(result.Captures, capture)
	}
	if err := a.checkPlan(project); err != nil {
		return AppCapture{}, err
	}
	return result, nil
}

func (a loadedApp) status(ctx context.Context, project *os.Root) (AppStatus, error) {
	result := AppStatus{App: a.name, Ready: true, Units: make([]AppUnitStatus, 0, len(a.units)-1)}
	for i, unit := range a.units {
		if err := ctx.Err(); err != nil {
			return AppStatus{}, err
		}
		status := unit.status(ctx, project)
		if status.State != "ready" {
			result.Ready = false
			result.Next = cmp.Or(result.Next, status.ID)
		}
		if i == len(a.units)-1 {
			result.Integration = status
		} else {
			result.Units = append(result.Units, status)
		}
	}
	if err := a.checkPlan(project); err != nil {
		return AppStatus{}, err
	}
	if err := ctx.Err(); err != nil {
		return AppStatus{}, err
	}
	return result, nil
}

func (u loadedUnit) status(ctx context.Context, project *os.Root) AppUnitStatus {
	result := AppUnitStatus{ID: u.ID, Manifest: u.Manifest, DependsOn: u.DependsOn}
	if u.missing {
		result.State = "missing-manifest"
		return result
	}
	comparison, err := compareManifest(ctx, project, u.Manifest, u.manifest, u.hash)
	if err != nil {
		result.State = "unverified"
		result.Detail = err.Error()
		return result
	}
	result.Comparison = &comparison
	result.State = "ready"
	if !comparison.Ready {
		result.State = "mismatch"
	}
	return result
}

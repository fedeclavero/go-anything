// Package migrate inventories a source tree and captures repeatable behavior
// for a bounded comparison between an existing command and its Go replacement.
package migrate

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

const (
	evidenceDir      = ".anything-go"
	maxEvidenceBytes = 16 << 20
)

// CaptureResult describes a successful capture without including output content.
type CaptureResult struct {
	Unit     string        `json:"unit"`
	Side     string        `json:"side"`
	Evidence string        `json:"evidence"`
	Cases    []CaptureCase `json:"cases"`
}

type CaptureCase struct {
	ID          string `json:"id"`
	ExitCode    int    `json:"exit_code"`
	StdoutBytes int    `json:"stdout_bytes"`
	StderrBytes int    `json:"stderr_bytes"`
}

// Comparison reports behavioral equivalence for the cases named by a manifest.
type Comparison struct {
	Unit  string           `json:"unit"`
	Ready bool             `json:"ready"`
	Cases []CaseComparison `json:"cases"`
}

type CaseComparison struct {
	ID         string   `json:"id"`
	Mismatches []string `json:"mismatches,omitempty"`
}

type evidence struct {
	Version        int            `json:"version"`
	Unit           string         `json:"unit"`
	Side           string         `json:"side"`
	ManifestSHA256 string         `json:"manifest_sha256"`
	Inputs         []fingerprint  `json:"inputs"`
	Cases          []recordedCase `json:"cases"`
}

type recordedCase struct {
	ID       string  `json:"id"`
	ExitCode *int    `json:"exit_code"`
	Stdout   *string `json:"stdout"`
	Stderr   *string `json:"stderr"`
}

// Capture runs each case twice on one side and publishes evidence atomically if
// the outcomes and input fingerprints agree.
func Capture(ctx context.Context, root, manifestPath, side string) (CaptureResult, error) {
	if side != "baseline" && side != "candidate" {
		return CaptureResult{}, errors.New("side must be baseline or candidate")
	}
	if err := ctx.Err(); err != nil {
		return CaptureResult{}, err
	}
	project, err := openProject(root)
	if err != nil {
		return CaptureResult{}, fmt.Errorf("project root: %w", err)
	}
	defer project.Close()

	manifestPath, err = localPath(manifestPath)
	if err != nil {
		return CaptureResult{}, fmt.Errorf("manifest: %w", err)
	}
	m, manifestHash, err := loadManifest(project, manifestPath)
	if err != nil {
		return CaptureResult{}, err
	}
	if dir, err := openEvidenceDir(project, m.Unit, false); err == nil {
		_ = dir.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return CaptureResult{}, fmt.Errorf("evidence for %q: %w", m.Unit, err)
	}
	paths, err := m.inputPaths(side)
	if err != nil {
		return CaptureResult{}, err
	}
	inputs, err := takeSnapshot(ctx, project, paths)
	if err != nil {
		return CaptureResult{}, err
	}
	for _, s := range m.Cases {
		if _, _, err := s.command(side).launchPaths(project); err != nil {
			return CaptureResult{}, fmt.Errorf("case %q %s: %w", s.ID, side, err)
		}
	}

	artifact := evidence{
		Version: schemaVersion, Unit: m.Unit, Side: side, ManifestSHA256: manifestHash,
		Inputs: inputs, Cases: make([]recordedCase, 0, len(m.Cases)),
	}
	result := CaptureResult{
		Unit: m.Unit, Side: side, Evidence: evidenceDir + "/" + m.Unit + "/" + side + ".json",
		Cases: make([]CaptureCase, 0, len(m.Cases)),
	}
	for _, s := range m.Cases {
		first, err := observe(ctx, project, s, side)
		if err != nil {
			return CaptureResult{}, fmt.Errorf("case %q %s run 1: %w", s.ID, side, err)
		}
		second, err := observe(ctx, project, s, side)
		if err != nil {
			return CaptureResult{}, fmt.Errorf("case %q %s run 2: %w", s.ID, side, err)
		}
		if first.exitCode != second.exitCode || !bytes.Equal(first.stdout, second.stdout) || !bytes.Equal(first.stderr, second.stderr) {
			return CaptureResult{}, fmt.Errorf("case %q %s produced unstable outcomes", s.ID, side)
		}
		artifact.Cases = append(artifact.Cases, recordedCase{
			ID: s.ID, ExitCode: new(first.exitCode),
			Stdout: new(base64.StdEncoding.EncodeToString(first.stdout)),
			Stderr: new(base64.StdEncoding.EncodeToString(first.stderr)),
		})
		result.Cases = append(result.Cases, CaptureCase{
			ID: s.ID, ExitCode: first.exitCode, StdoutBytes: len(first.stdout), StderrBytes: len(first.stderr),
		})
	}
	after, err := takeSnapshot(ctx, project, paths)
	if err != nil {
		return CaptureResult{}, err
	}
	if !slices.Equal(inputs, after) {
		return CaptureResult{}, errors.New("project inputs changed during capture")
	}
	data, err := readRegular(project, manifestPath, maxManifestBytes)
	if err != nil {
		return CaptureResult{}, fmt.Errorf("re-read manifest: %w", err)
	}
	if digest(data) != manifestHash {
		return CaptureResult{}, errors.New("manifest changed during capture")
	}
	if err := publishEvidence(ctx, project, artifact); err != nil {
		return CaptureResult{}, fmt.Errorf("publish %s evidence: %w", side, err)
	}
	return result, nil
}

// Compare validates both artifacts and their current inputs before comparing
// ordered, byte-exact outcomes.
func Compare(ctx context.Context, root, manifestPath string) (Comparison, error) {
	if err := ctx.Err(); err != nil {
		return Comparison{}, err
	}
	project, err := openProject(root)
	if err != nil {
		return Comparison{}, fmt.Errorf("project root: %w", err)
	}
	defer project.Close()
	manifestPath, err = localPath(manifestPath)
	if err != nil {
		return Comparison{}, fmt.Errorf("manifest: %w", err)
	}
	m, manifestHash, err := loadManifest(project, manifestPath)
	if err != nil {
		return Comparison{}, err
	}
	dir, err := openEvidenceDir(project, m.Unit, false)
	if err != nil {
		return Comparison{}, fmt.Errorf("evidence for %q: %w", m.Unit, err)
	}
	defer dir.Close()
	baseline, err := readEvidence(ctx, project, dir, m, manifestHash, "baseline")
	if err != nil {
		return Comparison{}, fmt.Errorf("baseline evidence: %w", err)
	}
	candidate, err := readEvidence(ctx, project, dir, m, manifestHash, "candidate")
	if err != nil {
		return Comparison{}, fmt.Errorf("candidate evidence: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Comparison{}, err
	}

	comparison := Comparison{Unit: m.Unit, Ready: true, Cases: make([]CaseComparison, 0, len(m.Cases))}
	for i, left := range baseline.Cases {
		right := candidate.Cases[i]
		result := CaseComparison{ID: left.ID}
		if *left.Stdout != *right.Stdout {
			result.Mismatches = append(result.Mismatches, "stdout")
		}
		if *left.Stderr != *right.Stderr {
			result.Mismatches = append(result.Mismatches, "stderr")
		}
		if *left.ExitCode != *right.ExitCode {
			result.Mismatches = append(result.Mismatches, "exit_code")
		}
		comparison.Ready = comparison.Ready && len(result.Mismatches) == 0
		comparison.Cases = append(comparison.Cases, result)
	}
	return comparison, nil
}

func readEvidence(ctx context.Context, project, dir *os.Root, m manifest, manifestHash, side string) (evidence, error) {
	var artifact evidence
	name := side + ".json"
	info, err := dir.Lstat(name)
	if err != nil {
		return artifact, err
	}
	if !info.Mode().IsRegular() {
		return artifact, fmt.Errorf("%s is not a regular evidence file", name)
	}
	data, err := readRegular(dir, name, maxEvidenceBytes)
	if err != nil {
		return artifact, err
	}
	if err := decodeStrict(data, &artifact); err != nil {
		return artifact, err
	}
	if artifact.Version != schemaVersion || artifact.Unit != m.Unit || artifact.Side != side {
		return artifact, errors.New("unexpected evidence version, unit, or side")
	}
	if !validDigest(artifact.ManifestSHA256) {
		return artifact, errors.New("invalid evidence manifest digest")
	}
	if artifact.ManifestSHA256 != manifestHash {
		return artifact, errors.New("evidence is stale because the manifest changed")
	}
	if len(artifact.Cases) != len(m.Cases) {
		return artifact, errors.New("evidence has an incomplete or unexpected case list")
	}
	for i, recorded := range artifact.Cases {
		if recorded.ID != m.Cases[i].ID {
			return artifact, fmt.Errorf("evidence case %d must be %q", i+1, m.Cases[i].ID)
		}
		if recorded.ExitCode == nil || *recorded.ExitCode < 0 ||
			!validStream(recorded.Stdout) || !validStream(recorded.Stderr) {
			return artifact, fmt.Errorf("case %q has an invalid or incomplete outcome", recorded.ID)
		}
		commandDir := m.Cases[i].command(side).Dir
		if _, err := resolvedPath(project, commandDir, true); err != nil {
			return artifact, fmt.Errorf("case %q dir: %w", recorded.ID, err)
		}
	}
	if artifact.Inputs == nil {
		return artifact, errors.New("missing evidence input fingerprints")
	}
	for _, input := range artifact.Inputs {
		if input.Path == "" || !validDigest(input.SHA256) {
			return artifact, errors.New("invalid evidence input fingerprint")
		}
	}
	paths, err := m.inputPaths(side)
	if err != nil {
		return artifact, err
	}
	current, err := takeSnapshot(ctx, project, paths)
	if err != nil {
		return artifact, err
	}
	if !slices.Equal(artifact.Inputs, current) {
		return artifact, errors.New("evidence input fingerprints are stale or incomplete")
	}
	return artifact, nil
}

func validDigest(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validStream(value *string) bool {
	if value == nil || len(*value) > base64.StdEncoding.EncodedLen(maxStreamBytes) ||
		strings.ContainsAny(*value, "\r\n") {
		return false
	}
	data, err := base64.StdEncoding.Strict().DecodeString(*value)
	return err == nil && len(data) <= maxStreamBytes
}

func openEvidenceDir(root *os.Root, unit string, create bool) (*os.Root, error) {
	parent, err := openEvidenceSubdir(root, evidenceDir, create)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return openEvidenceSubdir(parent, unit, create)
}

func openEvidenceSubdir(root *os.Root, name string, create bool) (*os.Root, error) {
	if create {
		if err := root.Mkdir(name, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("evidence path %q must be a real directory", name)
	}
	dir, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := dir.Stat(".")
	if err == nil && os.SameFile(info, opened) {
		return dir, nil
	}
	_ = dir.Close()
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("evidence directory %q changed while being opened", name)
}

func publishEvidence(ctx context.Context, project *os.Root, artifact evidence) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(artifact)
	if err != nil {
		return err
	}
	if len(data) >= maxEvidenceBytes {
		return fmt.Errorf("evidence exceeds %d bytes", maxEvidenceBytes)
	}
	data = append(data, '\n')
	dir, err := openEvidenceDir(project, artifact.Unit, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	name := ".capture-" + rand.Text()
	file, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer dir.Remove(name)
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return dir.Rename(name, artifact.Side+".json")
}

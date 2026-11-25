package migrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxStreamBytes = 64 << 10

type observation struct {
	stdout   []byte
	stderr   []byte
	exitCode int
}

func (c commandSpec) launchPaths(root *os.Root) (dir, executable string, err error) {
	dir, err = resolvedPath(root, c.Dir, true)
	if err != nil {
		return "", "", fmt.Errorf("dir: %w", err)
	}
	if c.localExecutable != "" {
		executable, err = resolvedPath(root, c.localExecutable, false)
		if err != nil {
			return "", "", fmt.Errorf("executable: %w", err)
		}
	} else {
		executable, err = exec.LookPath(c.Argv[0])
		if err != nil {
			return "", "", fmt.Errorf("launch: %w", err)
		}
	}
	return dir, executable, nil
}

func resolvedPath(root *os.Root, name string, directory bool) (string, error) {
	info, err := root.Stat(name)
	if err != nil {
		return "", err
	}
	if err := checkFileType(info, directory); err != nil {
		return "", err
	}
	path, err := filepath.EvalSymlinks(filepath.Join(root.Name(), name))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root.Name(), path)
	if err != nil || !filepath.IsLocal(relative) {
		return "", fmt.Errorf("path %q resolves outside the project root", name)
	}
	resolved, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, resolved) {
		return "", fmt.Errorf("path %q changed while being resolved", name)
	}
	return path, nil
}

func observe(ctx context.Context, root *os.Root, input scenario, side string) (observation, error) {
	var result observation
	spec := input.command(side)
	dir, executable, err := spec.launchPaths(root)
	if err != nil {
		return result, err
	}

	deadline, stop := context.WithTimeout(ctx, input.timeout())
	defer stop()
	runCtx, cancel := context.WithCancelCause(deadline)
	defer cancel(nil)
	cmd := exec.CommandContext(runCtx, executable, spec.Argv[1:]...)
	cmd.Args[0] = spec.Argv[0]
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input.Stdin)
	cmd.WaitDelay = 250 * time.Millisecond

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	defer stdout.Close()
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return result, err
	}
	defer stderr.Close()
	if err := cmd.Start(); err != nil {
		if cause := context.Cause(runCtx); cause != nil {
			return result, cause
		}
		return result, fmt.Errorf("launch: %w", err)
	}

	// Own the output reads so a descendant holding a pipe open cannot turn an
	// incomplete stream into a valid observation, even for a nonzero exit.
	stopClosing := context.AfterFunc(runCtx, func() {
		_ = stdout.Close()
		_ = stderr.Close()
	})
	defer stopClosing()
	var readers sync.WaitGroup
	readers.Go(func() { result.stdout = readStream(stdout, "stdout", cancel) })
	readers.Go(func() { result.stderr = readStream(stderr, "stderr", cancel) })
	readers.Wait()
	err = cmd.Wait()
	if cause := context.Cause(runCtx); cause != nil {
		return result, cause
	}
	if err == nil {
		return result, nil
	}
	if exited, ok := errors.AsType[*exec.ExitError](err); ok && exited.ExitCode() >= 0 {
		result.exitCode = exited.ExitCode()
		return result, nil
	}
	return result, fmt.Errorf("process: %w", err)
}

func readStream(reader io.Reader, name string, cancel context.CancelCauseFunc) []byte {
	data, err := io.ReadAll(io.LimitReader(reader, maxStreamBytes+1))
	if err != nil {
		cancel(fmt.Errorf("read %s: %w", name, err))
	} else if len(data) > maxStreamBytes {
		cancel(fmt.Errorf("%s exceeds %d bytes", name, maxStreamBytes))
	}
	return data
}

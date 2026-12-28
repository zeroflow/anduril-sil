// SPDX-License-Identifier: GPL-3.0-or-later

package lifecycle

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

// envRepo names the anduril-sil checkout that holds bin/build-fw.sh.
const envRepo = "ASIL_REPO"

// RepoRoot finds the anduril-sil checkout (design D8): $ASIL_REPO, else the
// first directory above the working directory that holds both anduril.lock
// and go.mod, else the same search above the asil executable.
func RepoRoot() (string, error) {
	if v := os.Getenv(envRepo); v != "" {
		if isRepoRoot(v) {
			return filepath.Abs(v)
		}
		return "", apperr.Failed("repo_not_found", "$"+envRepo+" does not name an anduril-sil checkout (anduril.lock and go.mod)",
			map[string]any{"path": v})
	}
	var starts []string
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		starts = append(starts, filepath.Dir(exe))
	}
	for _, dir := range starts {
		for {
			if isRepoRoot(dir) {
				return dir, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", apperr.Failed("repo_not_found",
		"cannot find the anduril-sil checkout to build the firmware; run asil inside it, set "+envRepo+", or pass --fw", nil)
}

func isRepoRoot(dir string) bool {
	for _, f := range []string{"anduril.lock", "go.mod"} {
		if fi, err := os.Stat(filepath.Join(dir, f)); err != nil || fi.IsDir() {
			return false
		}
	}
	return true
}

// buildTailLines is how much of the build output a build_failed carries.
const buildTailLines = 40

// Patch is a patched build (bin/build-fw.sh --patch FILE [--reverse]).
type Patch struct {
	File    string // absolute path of the patch file
	Reverse bool
}

// Backends of a target: the host build, and the AVR image in an emulator. On
// a target with one emulator that one is called avr, and yasimavr is another
// name for it; with two they are called yasimavr and simavr, and avr is
// another name for yasimavr.
const (
	BackendHost     = "host"
	BackendAVR      = "avr"
	BackendSimavr   = "simavr"
	BackendYasimavr = "yasimavr"
)

// alias turns the other name of an emulator into the one in has.
func alias(want string, has []string) string {
	switch {
	case want == BackendAVR && slices.Contains(has, BackendYasimavr):
		return BackendYasimavr
	case want == BackendYasimavr && slices.Contains(has, BackendAVR):
		return BackendAVR
	}
	return want
}

// Backends asks the build script which backends target has, the default
// first. It builds nothing. A target the fork does not have, or whose MCU
// has no backend at all, is left to the build to report.
func Backends(ctx context.Context, target string) ([]string, error) {
	if target == "fake" {
		return []string{BackendHost}, nil
	}
	repo, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	var out, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, filepath.Join(repo, "bin", "build-fw.sh"), target, "--backends")
	cmd.Dir, cmd.Stdout, cmd.Stderr = repo, &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, apperr.Infra("build_failed", "cannot tell the backends of "+target, map[string]any{"target": target, "error": err.Error(), "tail": stderr.String()})
	}
	return strings.Fields(out.String()), nil
}

// ResolveBackend returns the backend to build target for: want, or the
// target's default if want is empty. With a prebuilt firmware (fw) it is the
// one its build record names, and want must be empty.
func ResolveBackend(ctx context.Context, fw, target, want string) (string, error) {
	if want != "" && !slices.Contains([]string{BackendHost, BackendAVR, BackendSimavr, BackendYasimavr}, want) {
		return "", apperr.Failed("invalid_argument", "a backend is host, avr, simavr or yasimavr, not "+want, map[string]any{"backend": want})
	}
	if fw != "" {
		if want != "" {
			return "", apperr.Failed("invalid_argument", "--backend chooses what is built; it does not go with --fw", map[string]any{"backend": want, "fw": fw})
		}
		return recordBackend(fw), nil
	}
	has, err := Backends(ctx, target)
	switch {
	case err != nil:
		return "", err
	case want == "" && len(has) > 0:
		return has[0], nil
	case want != "" && len(has) > 0 && !slices.Contains(has, alias(want, has)):
		return "", apperr.Failed("backend_unavailable", "target "+target+" has no "+want+" backend, only "+strings.Join(has, ", "),
			map[string]any{"target": target, "backend": want, "available": has})
	}
	return alias(want, has), nil
}

// recordBackend reads the backend from the build record next to a firmware
// ("" without one).
func recordBackend(fw string) string {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(fw), "build-record.txt"))
	if err != nil {
		return ""
	}
	rec := "\n" + string(b)
	for _, n := range []string{BackendHost, BackendSimavr, BackendYasimavr} {
		if strings.Contains(rec, "\nbackend "+n+"\n") {
			if n == BackendYasimavr && !strings.Contains(rec, "\nmcu attiny1634\n") && !strings.Contains(rec, "\nmcu attiny85\n") {
				return BackendAVR // the only emulator of the other chips
			}
			return n
		}
	}
	return ""
}

// BuildArgs are the bin/build-fw.sh arguments for target (fake maps to
// --fake) and backend (empty: the target's default), with an optional patch.
func BuildArgs(target, backend string, p *Patch) []string {
	if target == "fake" {
		return []string{"--fake"}
	}
	args := []string{target}
	if backend != "" {
		args = append(args, "--backend", backend)
	}
	if p != nil {
		args = append(args, "--patch", p.File)
		if p.Reverse {
			args = append(args, "--reverse")
		}
	}
	return args
}

// ResolveFirmware returns the firmware binary: fw when given, else a build
// of target (fake maps to --fake) for backend by bin/build-fw.sh of the repo, with its
// output in logPath. The last line of the build's stdout is the binary.
func ResolveFirmware(ctx context.Context, fw, target, backend, logPath string) (string, error) {
	return ResolvePatchedFirmware(ctx, fw, target, backend, nil, logPath)
}

// ResolvePatchedFirmware is ResolveFirmware for a build with a patch (nil:
// none). A patch that does not apply is a build_failed whose detail names
// the patch.
func ResolvePatchedFirmware(ctx context.Context, fw, target, backend string, patch *Patch, logPath string) (string, error) {
	if fw != "" {
		abs, err := filepath.Abs(fw)
		if err == nil {
			var fi os.FileInfo
			if fi, err = os.Stat(abs); err == nil && (fi.IsDir() || fi.Mode()&0o111 == 0) {
				err = os.ErrPermission
			}
		}
		if err != nil {
			return "", apperr.Failed("invalid_argument", "--fw must name an executable firmware binary", map[string]any{"fw": fw})
		}
		return abs, nil
	}
	repo, err := RepoRoot()
	if err != nil {
		return "", err
	}
	args := BuildArgs(target, backend, patch)
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", apperr.Infra("build_failed", "cannot create the build log", map[string]any{"path": logPath, "error": err.Error()})
	}
	defer log.Close()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, filepath.Join(repo, "bin", "build-fw.sh"), args...)
	cmd.Dir = repo
	cmd.Stdout = &out
	cmd.Stderr = log
	runErr := cmd.Run()
	_, _ = log.Write(out.Bytes())
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	bin := lines[len(lines)-1]
	if runErr == nil && bin != "" {
		if _, err := os.Stat(bin); err == nil {
			return bin, nil
		}
	}
	detail := map[string]any{"target": target, "log": logPath, "tail": ReadTail(logPath, buildTailLines)}
	if patch != nil {
		detail["patch"] = patch.File
		detail["reverse"] = patch.Reverse
	}
	if runErr != nil {
		detail["error"] = runErr.Error()
	}
	return "", apperr.Infra("build_failed", "the firmware build for "+target+" failed", detail)
}

// ReadTail returns the last n lines of a file ("" when unreadable).
func ReadTail(path string, n int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

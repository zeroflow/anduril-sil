// SPDX-License-Identifier: GPL-3.0-or-later

// Package instance owns the identity and on-disk layout of an asil instance:
// the validated name, the state and runtime directories, the identity that
// binds the EEPROM to a target, and the run.json / spec.json files.
//
// Copied from esphome-sil internal/instance at commit 5e52905, without the
// API key, the ports and the LAN host code (design D7).
//
// Names are strict (never normalised); directories are disjoint per name and
// derived from absolute XDG variables only; both bases are private (0700,
// owned, not a symlink); a per-instance flock (lock.go) serialises up and
// down.
package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// MaxNameLen is the longest instance name.
const MaxNameLen = 32

var nameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// ValidateName checks an instance name before it is used in any path or
// argv. The name is never lower-cased or trimmed on the user's behalf; the
// message names the rule that was broken.
func ValidateName(name string) error {
	if len(name) <= MaxNameLen && nameRE.MatchString(name) {
		return nil
	}
	var why string
	switch {
	case name == "":
		why = "the name is empty"
	case len(name) > MaxNameLen:
		why = fmt.Sprintf("the name has %d characters, the maximum is %d", len(name), MaxNameLen)
	default:
		for _, r := range name {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				why = fmt.Sprintf("the name contains %q; only a-z, 0-9 and '-' are allowed (no upper case, no underscore)", r)
				break
			}
		}
		if why == "" {
			why = "the name must start and end with a letter or digit"
		}
	}
	return apperr.Failed("invalid_name",
		"invalid instance name: "+why+" (rule: 1-32 characters of a-z, 0-9 and '-', starting and ending with a letter or digit)",
		map[string]any{"name": name})
}

// Paths are the directories of one instance.
type Paths struct {
	Name     string
	StateDir string // $XDG_STATE_HOME/asil/<name>, fallback ~/.local/state/asil/<name>
	RunDir   string // $XDG_RUNTIME_DIR/asil/<name>, fallback /tmp/asil-$UID/<name>
}

// PathsFor resolves the directories of name. The name is validated first;
// nothing is created.
func PathsFor(name string) (Paths, error) {
	if err := ValidateName(name); err != nil {
		return Paths{}, err
	}
	state, err := StateBase()
	if err != nil {
		return Paths{}, err
	}
	return Paths{
		Name:     name,
		StateDir: filepath.Join(state, name),
		RunDir:   filepath.Join(RuntimeBase(), name),
	}, nil
}

// StateBase is the directory that holds one state dir per instance.
func StateBase() (string, error) {
	if v := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(v) {
		return filepath.Join(v, "asil"), nil
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return "", apperr.Infra("no_home", "cannot determine the home directory; set XDG_STATE_HOME", nil)
	}
	return filepath.Join(home, ".local", "state", "asil"), nil
}

// RuntimeBase is the directory that holds one run dir per instance.
func RuntimeBase() string {
	if rd := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(rd) {
		return filepath.Join(rd, "asil")
	}
	return filepath.Join("/tmp", "asil-"+strconv.Itoa(os.Getuid()))
}

// maxSocketPath is the longest AF_UNIX path (sun_path is 108 bytes with the
// terminating NUL).
const maxSocketPath = 107

// CheckSocketPath rejects a control socket path longer than sun_path
// allows, counted in bytes, before anything is built.
func (p Paths) CheckSocketPath() error {
	sock := p.APISock()
	if n := len(sock); n > maxSocketPath {
		return apperr.Infra("socket_path_too_long",
			fmt.Sprintf("socket path %s is %d bytes, the limit is %d; use a shorter XDG_RUNTIME_DIR or instance name", sock, n, maxSocketPath),
			map[string]any{"path": sock, "bytes": n, "max": maxSocketPath})
	}
	return nil
}

// File locations inside the run and state dirs.
func (p Paths) APISock() string      { return filepath.Join(p.RunDir, "api.sock") }
func (p Paths) RunJSON() string      { return filepath.Join(p.RunDir, "run.json") }
func (p Paths) SpecJSON() string     { return filepath.Join(p.RunDir, "spec.json") }
func (p Paths) BuildLog() string     { return filepath.Join(p.RunDir, "build.log") }
func (p Paths) ServeLog() string     { return filepath.Join(p.RunDir, "serve.log") }
func (p Paths) FirmwareLog() string  { return filepath.Join(p.RunDir, "firmware.log") }
func (p Paths) IdentityJSON() string { return filepath.Join(p.StateDir, "identity.json") }
func (p Paths) EEPROM() string       { return filepath.Join(p.StateDir, "eeprom.bin") }

// Identity binds an instance's EEPROM to the target it was created for.
type Identity struct {
	Schema  int    `json:"schema"`
	Target  string `json:"target"`
	Created string `json:"created"`
	// WebPort is the port of the page, once the instance has had one.
	WebPort int `json:"web_port,omitempty"`
}

// ReadIdentity loads identity.json. exists is false when the file is absent
// (first use). A malformed file is identity_corrupt and is never replaced
// silently.
func ReadIdentity(p Paths) (id Identity, exists bool, err error) {
	raw, rerr := os.ReadFile(p.IdentityJSON())
	if errors.Is(rerr, os.ErrNotExist) {
		return Identity{}, false, nil
	}
	if rerr != nil {
		return Identity{}, false, apperr.Infra("identity_failed", "cannot read identity.json", map[string]any{"path": p.IdentityJSON(), "error": rerr.Error()})
	}
	if err := json.Unmarshal(raw, &id); err != nil || id.Schema != 1 || id.Target == "" {
		return Identity{}, true, apperr.Infra("identity_corrupt",
			fmt.Sprintf("identity.json is unusable; delete %s to reset the instance (its EEPROM is lost)", p.StateDir),
			map[string]any{"path": p.IdentityJSON()})
	}
	return id, true, nil
}

// WriteIdentity writes identity.json for target, stamped now. A web port the instance
// already has stays.
func WriteIdentity(p Paths, target string) (Identity, error) {
	id := Identity{Schema: 1, Target: target, Created: clock.WallStamp(), WebPort: storedWebPort(p.IdentityJSON())}
	if err := saveIdentity(p, id); err != nil {
		return Identity{}, err
	}
	return id, nil
}

// EEPROMFor is the EEPROM file of target. The target of identity.json has eeprom.bin; each other
// light that the instance was switched to (asil light) has a file of its own next to it.
func EEPROMFor(p Paths, target string) (string, error) {
	id, exists, err := ReadIdentity(p)
	if err != nil {
		return "", err
	}
	if !exists || id.Target == target {
		return p.EEPROM(), nil
	}
	return sideEEPROM(p, target), nil
}

func sideEEPROM(p Paths, target string) string {
	return filepath.Join(p.StateDir, "eeprom-"+strings.ReplaceAll(target, "/", "_")+".bin")
}

// FreshEEPROM makes the next start of target begin with a blank EEPROM, and keeps those of all other
// lights. With rebind the instance belongs to target from then on, and the light it belonged to keeps
// its EEPROM in a file of its own. An identity.json that is missing or unusable is written anew.
func FreshEEPROM(p Paths, target string, rebind bool) error {
	fail := func(err error, path string) error {
		return apperr.Infra("identity_failed", "cannot erase the EEPROM", map[string]any{"path": path, "error": err.Error()})
	}
	erase := func(path string) error {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(err, path)
		}
		return nil
	}
	id, exists, err := ReadIdentity(p)
	known := exists && err == nil
	if err := erase(sideEEPROM(p, target)); err != nil {
		return err
	}
	if known && id.Target != target {
		if !rebind {
			return nil
		}
		if err := os.Rename(p.EEPROM(), sideEEPROM(p, id.Target)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(err, p.EEPROM())
		}
	} else if err := erase(p.EEPROM()); err != nil {
		return err
	}
	_, err = WriteIdentity(p, target)
	return err
}

func saveIdentity(p Paths, id Identity) error {
	if err := writeJSON(p.IdentityJSON(), id, 0o700); err != nil {
		return apperr.Infra("identity_failed", "cannot write identity.json", map[string]any{"path": p.IdentityJSON(), "error": err.Error()})
	}
	return nil
}

// writeJSON writes v to path through a temp file and rename, mode 0600, and
// makes sure the parent directory exists with dirMode.
func writeJSON(path string, v any, dirMode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(append(raw, '\n'))
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(name)
		return errors.Join(werr, cerr)
	}
	if err := os.Chmod(name, 0o600); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// RunFile is run.json: how later commands find a running instance. The
// supervisor writes it first, so a half-started instance can be found and
// stopped.
type RunFile struct {
	Schema   int     `json:"schema"`
	Instance string  `json:"instance"`
	PID      int     `json:"pid"`
	RunDir   string  `json:"run_dir"`
	APISock  string  `json:"api_sock"`
	Target   string  `json:"target"`
	Mode     string  `json:"mode"`
	Speed    float64 `json:"speed"`
	// Plant is the resolved plant; nil without one.
	Plant *plant.Summary `json:"plant,omitempty"`
	// Web is where the page is; nil without --web.
	Web *WebInfo `json:"web,omitempty"`
}

// WriteRunFile writes run.json atomically (tmp + rename, 0600).
func WriteRunFile(p Paths, rf RunFile) error {
	if err := writeJSON(p.RunJSON(), rf, 0o700); err != nil {
		return apperr.Infra("run_file_failed", "cannot write run.json", map[string]any{"path": p.RunJSON(), "error": err.Error()})
	}
	return nil
}

// ReadRunFile reads run.json of a running instance: a missing file, or one
// naming a dead or foreign PID (a supervisor that was SIGKILLed leaves its
// run.json behind), means the instance is not running (not_running).
func ReadRunFile(p Paths) (RunFile, error) {
	rf, err := LoadRunFile(p)
	if err != nil {
		return RunFile{}, err
	}
	if !ProcessAlive(rf, p.Name) {
		return RunFile{}, NotRunning(p.Name)
	}
	return rf, nil
}

// LoadRunFile reads run.json without checking that its PID is alive; down
// uses it to find and clean up what a dead supervisor left behind.
func LoadRunFile(p Paths) (RunFile, error) {
	raw, err := os.ReadFile(p.RunJSON())
	if errors.Is(err, os.ErrNotExist) {
		return RunFile{}, NotRunning(p.Name)
	}
	if err != nil {
		return RunFile{}, apperr.Infra("run_file_unreadable", "cannot read run.json", map[string]any{"path": p.RunJSON(), "error": err.Error()})
	}
	var rf RunFile
	if err := json.Unmarshal(raw, &rf); err != nil || rf.APISock == "" {
		return RunFile{}, apperr.Infra("run_file_invalid", "run.json is unreadable", map[string]any{"path": p.RunJSON()})
	}
	return rf, nil
}

// NotRunning is the not_running error for name.
func NotRunning(name string) error {
	return apperr.Failed("not_running", "instance "+name+" is not running", map[string]any{"instance": name})
}

// ProcessAlive reports whether rf names a live `asil serve <name>` process:
// the PID exists, /proc/<pid>/cmdline has the arguments "serve" and name, and
// the process is asil itself: argv[0] has the base name "asil" or
// /proc/<pid>/exe is the running executable (a renamed binary, or a test
// binary, that re-executes itself as the supervisor). A run.json that names a
// dead or foreign (reused) PID is treated as not running.
func ProcessAlive(rf RunFile, name string) bool {
	if !Alive(rf.PID) {
		return false
	}
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(rf.PID) + "/cmdline")
	if err != nil {
		return false
	}
	args := strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
	serving := false
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "serve" && args[i+1] == name {
			serving = true
			break
		}
	}
	if !serving {
		return false
	}
	return filepath.Base(args[0]) == "asil" || sameExecutable(rf.PID)
}

// sameExecutable reports whether /proc/<pid>/exe is the executable of this
// process.
func sameExecutable(pid int) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	other, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return false
	}
	return self == other
}

// Alive reports whether a process with this PID exists (and is not a zombie).
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	// a zombie (exited, not yet reaped by its parent) is not alive
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	if i := strings.LastIndexByte(string(raw), ')'); i >= 0 && i+2 < len(raw) {
		return raw[i+2] != 'Z'
	}
	return true
}

// Spec is spec.json: what the supervisor runs.
type Spec struct {
	Schema   int    `json:"schema"`
	Instance string `json:"instance"`
	// Firmware is the host firmware binary.
	Firmware string `json:"firmware"`
	// Target is the target up was asked for; the reported one comes from hello.
	Target string `json:"target"`
	// Backend is host or avr, or empty when up does not know it (--fw).
	Backend string `json:"backend,omitempty"`
	// Manual selects manual time; otherwise real time at Speed.
	Manual bool    `json:"manual"`
	Speed  float64 `json:"speed"`
	// Paused starts with the time standing still: the light was changed during a pause.
	Paused bool `json:"paused,omitempty"`
	// VBat and Temp are the boot inputs.
	VBat float64 `json:"vbat"`
	Temp float64 `json:"temp"`
	// WallLimitS is the firmware's --wall-limit in seconds (0 = off).
	WallLimitS int `json:"wall_limit_s"`
	// EEPROM is the firmware's EEPROM file.
	EEPROM string `json:"eeprom"`
	// Args are extra firmware arguments (tests).
	Args []string `json:"args,omitempty"`
	// SimpleUI locates the firmware's UI setting in the EEPROM; nil when it is not known (--fw).
	SimpleUI *plant.SimpleUI `json:"simple_ui,omitempty"`
	// Plant is the resolved plant (models and start state); nil runs
	// without one, with VBat and Temp fixed.
	Plant *plant.Config `json:"plant,omitempty"`
	// Repo is the checkout whose models and recordings the instance may load while it runs.
	Repo string `json:"repo,omitempty"`
	// Web, when set, serves the page.
	Web *WebSpec `json:"web,omitempty"`
}

// WriteSpec writes spec.json into the run dir.
func WriteSpec(p Paths, s Spec) error {
	if err := writeJSON(p.SpecJSON(), s, 0o700); err != nil {
		return apperr.Infra("run_file_failed", "cannot write spec.json", map[string]any{"path": p.SpecJSON(), "error": err.Error()})
	}
	return nil
}

// ReadSpec reads spec.json.
func ReadSpec(p Paths) (Spec, error) {
	raw, err := os.ReadFile(p.SpecJSON())
	if err != nil {
		return Spec{}, apperr.Infra("spec_unreadable", "cannot read spec.json", map[string]any{"path": p.SpecJSON(), "error": err.Error()})
	}
	var s Spec
	if err := json.Unmarshal(raw, &s); err != nil || s.Schema != 1 || s.Firmware == "" || s.EEPROM == "" || (!s.Manual && s.Speed <= 0) {
		return Spec{}, apperr.Infra("spec_invalid", "spec.json is unreadable", map[string]any{"path": p.SpecJSON()})
	}
	return s, nil
}

// EnsureStateDir makes the state base private and creates the instance's
// state dir (0700).
func EnsureStateDir(p Paths) error {
	if err := EnsurePrivateDir(filepath.Dir(p.StateDir)); err != nil {
		return err
	}
	if err := os.Mkdir(p.StateDir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return apperr.Infra("run_dir_failed", "cannot create the instance state directory", map[string]any{"path": p.StateDir, "error": err.Error()})
	}
	return CheckPrivateDir(p.StateDir)
}

// EnsureRunParent creates the runtime base (the /tmp/asil-$UID fallback or
// $XDG_RUNTIME_DIR/asil) if needed and insists that it is private.
func EnsureRunParent(p Paths) error {
	return EnsurePrivateDir(filepath.Dir(p.RunDir))
}

// ResetRunDir recreates the run dir empty (0700) inside a private runtime
// base, so every up starts with fresh runtime files.
func ResetRunDir(p Paths) error {
	if err := EnsureRunParent(p); err != nil {
		return err
	}
	if err := os.RemoveAll(p.RunDir); err != nil {
		return apperr.Infra("run_dir_failed", "cannot clear the run directory", map[string]any{"path": p.RunDir, "error": err.Error()})
	}
	if err := os.Mkdir(p.RunDir, 0o700); err != nil {
		return apperr.Infra("run_dir_failed", "cannot create the run directory", map[string]any{"path": p.RunDir, "error": err.Error()})
	}
	if err := os.Chmod(p.RunDir, 0o700); err != nil {
		return apperr.Infra("run_dir_failed", "cannot restrict the run directory", map[string]any{"path": p.RunDir, "error": err.Error()})
	}
	return nil
}

// RemoveRunDir deletes the run dir and everything in it.
func RemoveRunDir(p Paths) { _ = os.RemoveAll(p.RunDir) }

// EnsurePrivateDir creates dir (0700, parents 0755) if missing and then
// insists that it is private (CheckPrivateDir), so another local user cannot
// pre-create or redirect it (symlink or ownership race in /tmp).
func EnsurePrivateDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return apperr.Infra("run_dir_failed", "cannot create the directory's parent", map[string]any{"path": dir, "error": err.Error()})
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return apperr.Infra("run_dir_failed", "cannot create the directory", map[string]any{"path": dir, "error": err.Error()})
	}
	return CheckPrivateDir(dir)
}

// CheckPrivateDir insists that dir is a real directory (not a symlink) owned
// by this user with no group or other permissions (unsafe_runtime_dir).
func CheckPrivateDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return apperr.Infra("runtime_dir_unreadable", "cannot inspect the directory", map[string]any{"path": dir, "error": err.Error()})
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok || int(st.Uid) != os.Getuid() || fi.Mode().Perm()&0o077 != 0 {
		return apperr.Infra("unsafe_runtime_dir",
			"the directory must be a real directory owned by you with mode 0700; remove or fix it",
			map[string]any{"path": dir})
	}
	return nil
}

// Live lists, sorted, the instances under the runtime base whose run.json
// names a live `asil serve <name>` process. A missing runtime base means
// none; one that is not private is unsafe_runtime_dir. It never returns nil.
func Live() ([]string, error) {
	base := RuntimeBase()
	if _, err := os.Lstat(base); errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err := CheckPrivateDir(base); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, apperr.Infra("runtime_dir_unreadable", "cannot list the instance runtime directory",
			map[string]any{"path": base, "error": err.Error()})
	}
	live := []string{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p, err := PathsFor(e.Name())
		if err != nil {
			continue
		}
		rf, err := LoadRunFile(p)
		if err != nil || !ProcessAlive(rf, p.Name) {
			continue
		}
		live = append(live, p.Name)
	}
	return live, nil // ReadDir sorts by name
}

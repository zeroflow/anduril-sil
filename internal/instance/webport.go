// SPDX-License-Identifier: GPL-3.0-or-later

package instance

// Copied from esphome-sil internal/instance/port.go and lock.go at commit ae2823b, reduced
// to the one port an asil instance can have.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
)

// Web ports: the first one tried, how many, and the range --web-port may name.
const (
	DefaultWebPort = 8054
	webPortSpan    = 200
	minPort        = 1024
	maxPort        = 65535
)

// allocLockBudget is how long lockAlloc waits for another allocation.
const allocLockBudget = 10 * time.Second

// WebInfo is where the page of an instance is.
type WebInfo struct {
	URL    string `json:"url"`
	Listen string `json:"listen"`
	Port   int    `json:"port"`
}

// WebSpec is what the supervisor needs for the page.
type WebSpec struct {
	WebInfo
	AllowHosts []string `json:"allow_hosts,omitempty"`
	// UIDir serves the page from a directory instead of the binary.
	UIDir string `json:"ui_dir,omitempty"`
}

// storedWebPort reads web_port from one identity.json; anything unusable is 0.
func storedWebPort(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var id Identity
	if json.Unmarshal(raw, &id) != nil || id.WebPort < minPort || id.WebPort > maxPort {
		return 0
	}
	return id.WebPort
}

// AllocateWebPort decides the web port of instance p and stores it in its identity, which
// must exist:
//
//   - requested > 0 (--web-port): must be 1024 to 65535 (invalid_argument) and not another
//     instance's (port_claimed).
//   - otherwise the stored port: it is never moved; a taken one is reported when it is bound.
//   - otherwise the lowest port from 8054 that no other instance claims and that can be
//     bound on listen; none is no_free_port.
func AllocateWebPort(p Paths, listen string, requested int) (int, error) {
	if requested != 0 && (requested < minPort || requested > maxPort) {
		return 0, apperr.Failed("invalid_argument", fmt.Sprintf("--web-port %d is outside %d-%d", requested, minPort, maxPort),
			map[string]any{"port": requested, "min": minPort, "max": maxPort})
	}
	base := filepath.Dir(p.StateDir)
	release, err := lockAlloc(base)
	if err != nil {
		return 0, err
	}
	defer release()
	id, exists, err := ReadIdentity(p)
	if err != nil {
		return 0, err
	}
	if !exists {
		return 0, apperr.Infra("identity_failed", "the instance has no identity.json", map[string]any{"path": p.IdentityJSON()})
	}
	port, err := chooseWebPort(base, p.Name, requested, func(port int) bool { return TestBindWeb(listen, port) == nil })
	if err != nil || port == id.WebPort {
		return port, err
	}
	id.WebPort = port
	return port, saveIdentity(p, id)
}

func chooseWebPort(base, self string, requested int, bindable func(int) bool) (int, error) {
	paths, _ := filepath.Glob(filepath.Join(base, "*", "identity.json"))
	sort.Strings(paths) // the same owner every time when two files claim one port
	claimed := map[int]string{}
	own := 0
	for _, path := range paths {
		name, port := filepath.Base(filepath.Dir(path)), storedWebPort(path)
		if name == self {
			own = port
		} else if _, dup := claimed[port]; port != 0 && !dup {
			claimed[port] = name
		}
	}
	if requested != 0 {
		if owner, ok := claimed[requested]; ok {
			return 0, apperr.Failed("port_claimed",
				fmt.Sprintf("web port %d belongs to instance %s; choose another port", requested, owner),
				map[string]any{"port": requested, "instance": owner})
		}
		return requested, nil
	}
	if own != 0 {
		return own, nil
	}
	for port := DefaultWebPort; port < DefaultWebPort+webPortSpan; port++ {
		if _, taken := claimed[port]; !taken && bindable(port) {
			return port, nil
		}
	}
	return 0, apperr.Infra("no_free_port",
		fmt.Sprintf("no free web port in %d-%d; stop an instance or pass --web-port", DefaultWebPort, DefaultWebPort+webPortSpan-1),
		map[string]any{"from": DefaultWebPort, "to": DefaultWebPort + webPortSpan - 1})
}

// ListenWeb binds the web listener on listen:port. A taken port is port_in_use, naming the
// holder when visible; any other failure is port_bind_failed. It never picks another port.
func ListenWeb(listen string, port int) (net.Listener, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(listen, strconv.Itoa(port)))
	if err == nil {
		return ln, nil
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		return nil, apperr.Infra("port_bind_failed", fmt.Sprintf("cannot bind web port %d on %s: %v", port, listen, err),
			map[string]any{"port": port, "listen": listen, "error": err.Error()})
	}
	detail := map[string]any{"port": port, "listen": listen}
	msg := fmt.Sprintf("web port %d on %s is already in use", port, listen)
	if pid, cmd, ok := portHolder(port); ok {
		detail["holder"] = map[string]any{"pid": pid, "cmd": cmd}
		msg += fmt.Sprintf(" by pid %d (%s)", pid, cmd)
	}
	return nil, apperr.Infra("port_in_use", msg+"; pass --web-port to choose another", detail)
}

// TestBindWeb test-binds listen:port and closes it again.
func TestBindWeb(listen string, port int) error {
	ln, err := ListenWeb(listen, port)
	if err != nil {
		return err
	}
	return ln.Close()
}

// WebURL is the address of the page: the listen address, or for a wildcard listen the
// address this machine uses towards its network.
func WebURL(listen string, port int) string {
	host := listen
	if ip := net.ParseIP(listen); ip == nil || ip.IsUnspecified() {
		host = outboundIP()
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
}

// outboundIP is the source address of the default route: connecting a UDP socket picks it
// and sends nothing (the destination is a documentation address). 127.0.0.1 without a route.
func outboundIP() string {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	host, _, err := net.SplitHostPort(c.LocalAddr().String())
	if err != nil {
		return "127.0.0.1"
	}
	return host
}

// lockAlloc takes the lock that serialises the choice of ports across instances. It waits
// up to 10 s for another one.
func lockAlloc(base string) (release func(), err error) {
	path := filepath.Join(base, ".alloc.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, apperr.Infra("lock_failed", "cannot open the allocation lock", map[string]any{"path": path, "error": err.Error()})
	}
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, allocLockBudget)
	defer cancel()
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || clk.Sleep(ctx, 20*time.Millisecond) != nil {
			_ = f.Close()
			return nil, apperr.Infra("lock_failed", "cannot take the allocation lock", map[string]any{"path": path, "error": err.Error()})
		}
	}
}

// portHolder finds the process that listens on TCP port through /proc. Best effort: other
// users' processes are not visible.
func portHolder(port int) (pid int, cmd string, ok bool) {
	inodes := listenInodes(port)
	if len(inodes) == 0 {
		return 0, "", false
	}
	procs, _ := filepath.Glob("/proc/[0-9]*")
	for _, dir := range procs {
		fds, err := os.ReadDir(filepath.Join(dir, "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(dir, "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(link, "socket:[") || !inodes[strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")] {
				continue
			}
			if n, err := strconv.Atoi(filepath.Base(dir)); err == nil {
				raw, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
				return n, strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " ")), true
			}
		}
	}
	return 0, "", false
}

// listenInodes returns the socket inodes in LISTEN state on port.
func listenInodes(port int) map[string]bool {
	inodes := map[string]bool{}
	for _, file := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(file)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 10 || fields[3] != "0A" {
				continue // the header too
			}
			_, hexPort, _ := strings.Cut(fields[1], ":")
			if n, err := strconv.ParseUint(hexPort, 16, 32); err == nil && int(n) == port {
				inodes[fields[9]] = true
			}
		}
		_ = f.Close()
	}
	return inodes
}

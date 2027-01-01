// SPDX-License-Identifier: GPL-3.0-or-later

package instance

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

func webPaths(t *testing.T, name string) Paths {
	t.Helper()
	p, err := PathsFor(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureStateDir(p); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteIdentity(p, "test/light"); err != nil {
		t.Fatal(err)
	}
	return p
}

func errCode(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

// A port is chosen once, belongs to its instance and survives a new EEPROM.
func TestAllocateWebPort(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a, b := webPaths(t, "a"), webPaths(t, "b")
	pa, err := AllocateWebPort(a, "127.0.0.1", 0)
	if err != nil || pa < DefaultWebPort {
		t.Fatalf("first port %d, %v", pa, err)
	}
	pb, err := AllocateWebPort(b, "127.0.0.1", 0)
	if err != nil || pb <= pa {
		t.Errorf("second instance got %d after %d, %v", pb, pa, err)
	}
	if _, err := AllocateWebPort(b, "127.0.0.1", pa); errCode(err) != "port_claimed" {
		t.Errorf("another instance's port: %v", err)
	}
	for _, bad := range []int{-1, 80, 70000} {
		if _, err := AllocateWebPort(b, "127.0.0.1", bad); errCode(err) != "invalid_argument" {
			t.Errorf("port %d: %v", bad, err)
		}
	}
	if _, err := WriteIdentity(a, "test/other"); err != nil { // --fresh-eeprom
		t.Fatal(err)
	}
	// sticky even when something else holds it: that is reported at the bind
	ln, err := ListenWeb("127.0.0.1", pa)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if again, err := AllocateWebPort(a, "127.0.0.1", 0); err != nil || again != pa {
		t.Errorf("port moved from %d to %d, %v", pa, again, err)
	}
	if err := TestBindWeb("127.0.0.1", pa); errCode(err) != "port_in_use" || !strings.Contains(err.Error(), "pid") {
		t.Errorf("bind of a taken port: %v", err)
	}
	if got, err := AllocateWebPort(a, "127.0.0.1", 18054); err != nil || got != 18054 || storedWebPort(a.IdentityJSON()) != 18054 {
		t.Errorf("--web-port: %d, %v", got, err)
	}
}

func TestChooseWebPortFull(t *testing.T) {
	if _, err := chooseWebPort(t.TempDir(), "a", 0, func(int) bool { return false }); errCode(err) != "no_free_port" {
		t.Errorf("no bindable port: %v", err)
	}
}

func TestWebURL(t *testing.T) {
	for listen, want := range map[string]string{"127.0.0.1": "http://127.0.0.1:8054/", "::1": "http://[::1]:8054/"} {
		if got := WebURL(listen, 8054); got != want {
			t.Errorf("WebURL(%s) = %s", listen, got)
		}
	}
	got := strings.TrimSuffix(strings.TrimPrefix(WebURL("0.0.0.0", 8054), "http://"), "/")
	host, _, err := net.SplitHostPort(got)
	if ip := net.ParseIP(host); err != nil || ip == nil || ip.IsUnspecified() {
		t.Errorf("WebURL of a wildcard: %s", got)
	}
}

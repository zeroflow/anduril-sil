// SPDX-License-Identifier: GPL-3.0-or-later

package lifecycle

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/instance"
)

// DefaultListen keeps the page on this machine.
const DefaultListen = "127.0.0.1"

// checkWeb validates and normalises the web flags. Adapted from esphome-sil
// internal/lifecycle at commit ae2823b.
func (o *UpOptions) checkWeb() error {
	if !o.Web {
		for flag, given := range map[string]bool{"listen": o.Listen != "", "web-port": o.WebPort != 0, "allow-host": len(o.AllowHosts) > 0, "ui-dir": o.UIDir != ""} {
			if given {
				return apperr.Failed("invalid_argument", "--"+flag+" needs --web", map[string]any{"flag": flag})
			}
		}
		return nil
	}
	if o.Listen == "" {
		o.Listen = DefaultListen
	}
	ip := net.ParseIP(o.Listen)
	if ip == nil {
		return apperr.Failed("invalid_argument", fmt.Sprintf("--listen needs an IP address such as 127.0.0.1 or 0.0.0.0, got %q", o.Listen),
			map[string]any{"listen": o.Listen})
	}
	o.Listen = ip.String()
	var hosts []string
	for _, h := range o.AllowHosts {
		norm := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
		if !validHostName(norm) {
			return apperr.Failed("invalid_argument", fmt.Sprintf("--allow-host needs a host name of letters, digits, '-' and '.', got %q", h),
				map[string]any{"allow_host": h})
		}
		if !slices.Contains(hosts, norm) {
			hosts = append(hosts, norm)
		}
	}
	o.AllowHosts = hosts
	if o.UIDir != "" {
		abs, err := filepath.Abs(o.UIDir)
		if err == nil {
			_, err = os.Stat(filepath.Join(abs, "index.html"))
		}
		if err != nil {
			return apperr.Failed("invalid_argument", "--ui-dir needs a directory with index.html", map[string]any{"ui_dir": o.UIDir, "error": err.Error()})
		}
		o.UIDir = abs
	}
	return nil
}

// validHostName reports whether s is a plausible DNS name: labels of 1 to 63 letters,
// digits and '-' that neither start nor end with '-', at most 253 bytes in all.
func validHostName(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' ||
			strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
	}
	return true
}

// webSpec chooses the port and test-binds it, so that a taken one is told before the build.
// It is nil without --web.
func (o *UpOptions) webSpec(p instance.Paths) (*instance.WebSpec, error) {
	if !o.Web {
		return nil, nil
	}
	port, err := instance.AllocateWebPort(p, o.Listen, o.WebPort)
	if err != nil {
		return nil, err
	}
	if err := instance.TestBindWeb(o.Listen, port); err != nil {
		return nil, err
	}
	return &instance.WebSpec{WebInfo: instance.WebInfo{URL: instance.WebURL(o.Listen, port), Listen: o.Listen, Port: port},
		AllowHosts: o.AllowHosts, UIDir: o.UIDir}, nil
}

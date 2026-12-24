// SPDX-License-Identifier: GPL-3.0-or-later

package instance

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

// LockInstance takes the per-instance lock (flock on <StateDir>/.lock) that
// up and down hold from their first step to their return, so two concurrent
// commands for the same instance cannot race on its run dir, identity or
// EEPROM. A held lock is instance_busy. The state base must be private; the
// kernel drops the lock when the process exits.
func LockInstance(p Paths) (release func(), err error) {
	if err := EnsureStateDir(p); err != nil {
		return nil, err
	}
	path := filepath.Join(p.StateDir, ".lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, apperr.Infra("lock_failed", "cannot open the instance lock", map[string]any{"path": path, "error": err.Error()})
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, apperr.Failed("instance_busy",
				"another up or down of instance "+p.Name+" is in progress; wait for it to finish",
				map[string]any{"instance": p.Name})
		}
		return nil, apperr.Infra("lock_failed", "cannot lock the instance", map[string]any{"error": err.Error()})
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

//go:build unix

package olm

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A FIFO at the configured path must refuse fast, not stall the
// preflight: openLocalFile's open is non-blocking, so no read ever
// waits for a writer that never comes. A regression to a plain open
// blocks on the FIFO until the suite's patience runs out.
func TestReadLocalManifestRefusesAFIFOFast(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, crdsManifest)
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	s := overrideSettings(strings.Repeat("c", 64), strings.Repeat("d", 64))
	s.CrdManifestsFile = fifo
	s.OlmManifestsFile = filepath.Join(dir, olmManifest)

	done := make(chan error, 1)
	go func() {
		_, err := readLocalManifest(s, crdsManifest)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("readLocalManifest(FIFO) = %v, want the regular-file refusal", err)
		}
	case <-time.After(hangFailSafe):
		t.Fatalf("the FIFO read did not return within %s: the open blocks waiting for a writer", hangFailSafe)
	}
}

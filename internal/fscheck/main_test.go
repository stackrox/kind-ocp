package fscheck_test

import (
	"testing"

	"github.com/stackrox/kind-ocp/internal/testscratch"
)

// TestMain lives in the external test package because testscratch
// checks the chain through fscheck itself — an in-package TestMain
// would close an import cycle.
func TestMain(m *testing.M) {
	testscratch.Main(m)
}

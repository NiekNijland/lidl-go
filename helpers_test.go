package lidl_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

const (
	groentenFruit   = "/h/groenten-fruit/h10071012"
	kaasZuivel      = "/h/kaas-zuivel-eieren/h10095761"
	flyerPath       = "/h/groenten-fruit/h10071012"
	storeIndexPath  = "/s/nl-NL/winkel/"
	storeScriptPath = "/s/storesearch-frontend/26_23_4/entry/index.js"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}

	return string(content)
}

func asError(t *testing.T, err error) *lidl.Error {
	t.Helper()

	var apiErr *lidl.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *lidl.Error, got %T: %v", err, err)
	}

	return apiErr
}

// expectReason asserts the reason and returns the error for further assertions.
func expectReason(t *testing.T, err error, reason lidl.Reason) *lidl.Error {
	t.Helper()

	if err == nil {
		t.Fatalf("expected reason %s, got no error", reason)
	}

	apiErr := asError(t, err)
	if apiErr.Reason != reason {
		t.Fatalf("expected reason %s, got %s (%s)", reason, apiErr.Reason, apiErr.Message)
	}

	return apiErr
}

// requireReason asserts the reason and discards the error.
func requireReason(t *testing.T, err error, reason lidl.Reason) {
	t.Helper()

	_ = expectReason(t, err, reason)
}

func mustNoError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()

	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func contains(t *testing.T, haystack, needle string) {
	t.Helper()

	if !strings.Contains(haystack, needle) {
		t.Fatalf("expected %q to contain %q", haystack, needle)
	}
}

func notContains(t *testing.T, haystack, needle string) {
	t.Helper()

	if strings.Contains(haystack, needle) {
		t.Fatalf("expected %q not to contain %q", haystack, needle)
	}
}

func newHarness(t *testing.T, opts ...lidl.Option) *lidltest.Harness {
	t.Helper()

	return lidltest.NewHarness(t, opts...)
}

func nan() float64 { return math.NaN() }

func timeFromUnix(seconds int64) time.Time { return time.Unix(seconds, 0).UTC() }

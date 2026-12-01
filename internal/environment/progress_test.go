//go:build linux

package environment

import (
	"strings"
	"sync"
	"testing"

	"github.com/JunYupK/JunKloud/internal/executil"
	"github.com/JunYupK/JunKloud/internal/testutil"
)

// The platform preload reports each image once, in order; a Manager without a
// progress function (and a nil function) never panics.
func TestManagerProgressReportsPhases(t *testing.T) {
	dir := t.TempDir()
	ok := func(string, []string) (executil.Result, error) { return executil.Result{}, nil }

	var mu sync.Mutex
	var got []string
	m := New(dir, openTestStore(t, dir), WithRunner(&fakeRunner{respond: ok}), WithProgress(func(msg string) {
		mu.Lock()
		got = append(got, msg)
		mu.Unlock()
	}))
	testutil.Equal(t, len(m.preloadPlatformImages(bg, "junkloud-0123456789ab", "amd64")), 0)
	want := []string{
		"이미지 준비: " + ProbeImage.Name,
		"이미지 준비: " + MetricsServerImage.Name,
		"이미지 준비: " + CloudProviderKindImage.Name,
		"이미지 준비: " + EnvoyProxyImage.Name,
	}
	testutil.Equal(t, got, want)
	for _, msg := range got {
		if !strings.HasPrefix(msg, "이미지 준비: ") {
			t.Fatalf("unexpected message %q", msg)
		}
	}

	// Nil function, and no option at all: no-ops.
	for _, opts := range [][]Option{{WithProgress(nil)}, {}} {
		opts = append(opts, WithRunner(&fakeRunner{respond: ok}))
		quiet := New(t.TempDir(), openTestStore(t, dir), opts...)
		quiet.progress("아무 일도 없음")
		testutil.Equal(t, len(quiet.preloadPlatformImages(bg, "junkloud-0123456789ab", "amd64")), 0)
	}
}

//go:build linux

package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/JunYupK/JunKloud/internal/author"
)

func TestFormatProgressExample(t *testing.T) {
	now := time.Date(2026, 12, 1, 21, 4, 5, 0, time.Local)
	got := formatProgress(now, author.ProgressEvent{ProblemID: "image-001", Seed: 1, Seeds: 2, Kind: author.StageWrong, Index: 2, Count: 4, Done: true, Matched: true})
	if got != "[21:04:05] image-001 · seed 1/2 · 오답 2/4 · 기대대로" {
		t.Fatalf("got %q", got)
	}
}

// Progress lines are printed while validating spoiler-sensitive problems at
// home: they must name the stage kind only, never the case.
func TestValidationProgressHidesCaseIDs(t *testing.T) {
	now := time.Now()
	for _, kind := range []author.StageKind{author.StageInitial, author.StageSolved, author.StageWrong, author.StageAlternative, author.StageReset} {
		for _, done := range []bool{false, true} {
			for _, matched := range []bool{false, true} {
				e := author.ProgressEvent{ProblemID: "image-001", Seed: 1, Seeds: 2, Kind: kind, Index: 1, Count: 3, Done: done, Matched: matched}
				if line := formatProgress(now, e); strings.Contains(line, "hardcoded-values") || strings.Contains(line, "alternative-") {
					t.Fatalf("line reveals a case: %q", line)
				}
			}
		}
	}
}

// Both callbacks write only to the writer they are given (the command's
// stderr), one timestamped line per call, so stdout keeps its report lines.
func TestCLIWiresProgressToStderr(t *testing.T) {
	var stdout, stderr strings.Builder
	now := func() time.Time { return time.Date(2026, 12, 1, 21, 4, 5, 0, time.Local) }
	env, val := progressSinks(&stderr, now)
	env("이미지 준비: docker.io/library/busybox:1.37.0")
	val(author.ProgressEvent{ProblemID: "image-001", Seed: 1, Seeds: 2, Kind: author.StageInitial, Index: 1, Count: 1})
	want := "[21:04:05] 이미지 준비: docker.io/library/busybox:1.37.0\n[21:04:05] image-001 · seed 1/2 · 초기 · 진행 중\n"
	if stderr.String() != want || stdout.Len() != 0 {
		t.Fatalf("stderr %q stdout %q", stderr.String(), stdout.String())
	}
}

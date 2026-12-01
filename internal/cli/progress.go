//go:build linux

package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/JunYupK/JunKloud/internal/author"
	"github.com/JunYupK/JunKloud/internal/environment"
)

// stageLabel names a stage kind for the learner. It never contains a case ID.
func stageLabel(e author.ProgressEvent) string {
	switch e.Kind {
	case author.StageInitial:
		return "초기"
	case author.StageSolved:
		return "모범 풀이"
	case author.StageWrong:
		return fmt.Sprintf("오답 %d/%d", e.Index, e.Count)
	case author.StageAlternative:
		return fmt.Sprintf("대안 %d/%d", e.Index, e.Count)
	case author.StageReset:
		return "reset"
	}
	return string(e.Kind)
}

// formatProgress renders one validation event as a stderr line, for example
// "[21:04:05] image-001 · seed 1/2 · 오답 2/4 · 기대대로". A stage start has no
// result yet; an end says whether the stage met its expectation. It shows the
// stage kind and counters only, never a case ID: the user validates problems
// whose wrong answers must stay unseen.
func formatProgress(now time.Time, e author.ProgressEvent) string {
	line := fmt.Sprintf("[%s] %s · seed %d/%d · %s", now.Format("15:04:05"), e.ProblemID, e.Seed, e.Seeds, stageLabel(e))
	switch {
	case !e.Done:
		return line + " · 진행 중"
	case e.Matched:
		return line + " · 기대대로"
	}
	return line + " · 기대와 다름"
}

// progressSinks returns the environment and validation progress callbacks;
// both write only to w (the command's stderr), one line per call.
func progressSinks(w io.Writer, now func() time.Time) (environment.ProgressFunc, func(author.ProgressEvent)) {
	env := func(msg string) { fmt.Fprintf(w, "[%s] %s\n", now().Format("15:04:05"), msg) }
	val := func(e author.ProgressEvent) { fmt.Fprintln(w, formatProgress(now(), e)) }
	return env, val
}

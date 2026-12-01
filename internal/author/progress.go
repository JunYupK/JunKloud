//go:build linux

package author

import "strings"

// StageKind names the kind of one validation stage. Progress output shows the
// kind only: a case's ID would spoil what a wrong answer looks like.
type StageKind string

const (
	StageInitial     StageKind = "initial"
	StageSolved      StageKind = "solved"
	StageWrong       StageKind = "wrong"
	StageAlternative StageKind = "alternative"
	StageReset       StageKind = "reset"
)

// ProgressEvent reports the start (Done false) and the end (Done true) of one
// stage of one seed. Index and Count number the stages of the same Kind,
// 1-based. Matched is meaningful only when Done: the stage met its
// expectation. The event carries no case ID.
type ProgressEvent struct {
	ProblemID   string
	Seed, Seeds int
	Kind        StageKind
	Index       int
	Count       int
	Done        bool
	Matched     bool
}

// caseKind classifies a problem case: IDs starting with "alternative-" are
// alternative answers, every other case is a wrong answer.
func caseKind(id string) StageKind {
	if strings.HasPrefix(id, "alternative-") {
		return StageAlternative
	}
	return StageWrong
}

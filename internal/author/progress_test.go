//go:build linux

package author_test

import (
	"testing"

	"github.com/JunYupK/JunKloud/internal/author"
	"github.com/JunYupK/JunKloud/internal/model"
	"github.com/JunYupK/JunKloud/internal/testutil"
)

func TestValidatorProgressEvents(t *testing.T) {
	p := loadFixture(t)
	wrong, alt := p.Cases[0], p.Cases[1]
	if wrong.ID != "wrong-replicas" || alt.ID != "alt-short-image" {
		t.Fatalf("fixture cases changed: %q %q", wrong.ID, alt.ID)
	}
	second := wrong
	second.ID = "wrong-second"
	alt.ID = "alternative-x"
	p.Cases = []model.Case{wrong, second, alt}

	h := newHarness(t)
	var events []author.ProgressEvent
	h.progress = func(e author.ProgressEvent) { events = append(events, e) }
	record, err := h.validate(p, 1, 2)
	testutil.NoError(t, err)
	testutil.Equal(t, record.Passed, true)

	type stage struct {
		kind       author.StageKind
		index, cnt int
	}
	stages := []stage{
		{author.StageInitial, 1, 1}, {author.StageSolved, 1, 1},
		{author.StageWrong, 1, 2}, {author.StageWrong, 2, 2},
		{author.StageAlternative, 1, 1}, {author.StageReset, 1, 1},
	}
	var want []author.ProgressEvent
	for seed := 1; seed <= 2; seed++ {
		for _, s := range stages {
			base := author.ProgressEvent{ProblemID: p.ID, Seed: seed, Seeds: 2, Kind: s.kind, Index: s.index, Count: s.cnt}
			start, end := base, base
			end.Done, end.Matched = true, true
			want = append(want, start, end)
		}
	}
	testutil.Equal(t, events, want)
}

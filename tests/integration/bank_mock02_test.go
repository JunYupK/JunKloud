//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/JunYupK/JunKloud/internal/author"
	"github.com/JunYupK/JunKloud/internal/testutil"
)

// TestMock02BankSmoke runs once on frozen source before the full cycles: it
// proves the offline images run and the solved state of every mock-02
// package so far satisfies its live criteria.
func TestMock02BankSmoke(t *testing.T) {
	b := openBankRuntime(t)
	testutil.NoError(t, author.PrepareEnvironment(context.Background(), b.m, b.id, b.cfg.Images))
	smokeBank(t, b, loadGroup(t, mock02IDs))
}

// TestMock02Bank validates every mock-02 package on all its seeds and cases
// (initial, solved, each case, reset), one subtest per problem. Run one task's
// problems with -run '^TestMock02Bank$/^(id1|id2)$'. A -run filter that
// leaves fewer than five problems skips the practice-5 CLI step, and once the
// group has five or more it fails under a filter (ruling P3: the problem
// subtests' PASS is the evidence). config-volume-001 plants a Secret value:
// mock02Forbidden hands it to the leak guard, which fails the run if any
// evaluation shows it (ruling P4).
func TestMock02Bank(t *testing.T) {
	validateGroupGuarded(t, loadGroup(t, mock02IDs), true, mock02Forbidden)
}

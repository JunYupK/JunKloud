//go:build linux

package integration

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JunYupK/JunKloud/internal/author"
	"github.com/JunYupK/JunKloud/internal/model"
	"github.com/JunYupK/JunKloud/internal/problem"
	"github.com/JunYupK/JunKloud/internal/testutil"
)

// The 13 new problems of mock-02 are added by Tasks 2 to 6. Each task appends
// its IDs to mock02IDs and its rows to the tables below.
//
//	Task 2 (design-build): job-parallel-001, command-args-001, native-sidecar-001

// mock02IDs lists every mock-02 problem written so far, in task order.
var mock02IDs = []string{"job-parallel-001", "command-args-001", "native-sidecar-001"}

// mock02DesignBuildIDs is the design-build-2 coverage group.
var mock02DesignBuildIDs = []string{"job-parallel-001", "command-args-001", "native-sidecar-001"}

var mock02Domains = map[string]string{
	"job-parallel-001":   model.DomainDesignBuild,
	"command-args-001":   model.DomainDesignBuild,
	"native-sidecar-001": model.DomainDesignBuild,
}

var mock02Types = map[string]string{
	"job-parallel-001":   "build",
	"command-args-001":   "modify",
	"native-sidecar-001": "build",
}

var mock02Difficulties = map[string]string{
	"job-parallel-001":   "easy",
	"command-args-001":   "easy",
	"native-sidecar-001": "hard",
}

var mock02Points = map[string]int{
	"job-parallel-001":   4,
	"command-args-001":   5,
	"native-sidecar-001": 7,
}

// mock02InitialScores pins the score of the untouched environment.
var mock02InitialScores = map[string]int{
	"job-parallel-001":   0,
	"command-args-001":   0,
	"native-sidecar-001": 0,
}

var mock02Capabilities = map[string][]string{
	"job-parallel-001":   nil,
	"command-args-001":   nil,
	"native-sidecar-001": nil,
}

// mock02Cases maps problem ID -> case ID -> expected score. The table pins the
// exact case set of each package.
var mock02Cases = map[string]map[string]int{
	"job-parallel-001": {
		"serial-job":                   3,
		"single-completion":            1,
		"default-backoff":              3,
		"wrong-output":                 3,
		"failing-job":                  2,
		"alternative-on-failure-retry": 4,
	},
	"command-args-001": {
		"literal-dollar":          3,
		"release-missing":         3,
		"command-only":            4,
		"swapped-order":           4,
		"alternative-printf-args": 5,
	},
	"native-sidecar-001": {
		"classic-sidecar":                   1,
		"blocking-init":                     2,
		"separate-volumes":                  5,
		"wrong-file":                        6,
		"alternative-sidecar-mount-at-data": 7,
	},
}

// mock02Order pins each package's criteria, in order.
var mock02Order = map[string][]string{
	"job-parallel-001":   {"job", "fan-out", "job-completed", "job-output"},
	"command-args-001":   {"env-vars", "command-args", "ready", "greeting-line", "release-line"},
	"native-sidecar-001": {"pod", "sidecar-declared", "shared-volume", "sidecar-running", "ready", "app-events", "shipped-lines"},
}

// mock02Phrases are pinned in each question: every graded literal and every
// grading sentence the learner needs.
var mock02Phrases = map[string][]string{
	"job-parallel-001": {
		"create a Job named `shred-batch`",
		"container named `worker`",
		"prints `shredded`",
		"6 completions",
		"2 Pods at a time",
		"`backoffLimit: 2`",
		"worth 1 point",
	},
	"command-args-001": {
		"Deployment `greeter`",
		"`GREETING=Hello`",
		"`TARGET=CKAD`",
		"`RELEASE=v2`",
		"`command` is exactly `[\"sh\", \"-c\"]`",
		"`args`",
		"`Hello, CKAD!`",
		"`release=v2`",
		"loop that runs forever",
		"only the log lines are graded",
		"3-second window, 60-second limit",
		"Each requirement is worth 1 point",
	},
	"native-sidecar-001": {
		"Pod `collector`",
		"container `app`",
		"native sidecar `log-tail`",
		"`restartPolicy: Always`",
		"emptyDir volume named `logs`",
		"`/var/log/app`",
		"`app.log`",
		"`shipped.log`",
		"`event <n>`",
		"`shipped: `",
		"worth 1 point",
	},
}

// mock02UngradedClauses may appear in no question: a "do not change X"
// sentence is written only when it is graded, and none of these packages
// grades one.
var mock02UngradedClauses = []string{"do not change", "must not change", "keep the", "leave the", "unchanged"}

func mock02Load(t *testing.T) []model.Problem {
	t.Helper()
	return loadGroup(t, mock02IDs)
}

// The tables describe exactly the packages in mock02IDs.
func TestMock02ContentTables(t *testing.T) {
	for _, table := range []int{len(mock02Domains), len(mock02Types), len(mock02Difficulties), len(mock02Points),
		len(mock02InitialScores), len(mock02Capabilities), len(mock02Cases), len(mock02Order), len(mock02Phrases)} {
		testutil.Equal(t, table, len(mock02IDs))
	}
	for _, id := range mock02IDs {
		for name, ok := range map[string]bool{
			"domain": mock02Domains[id] != "", "type": mock02Types[id] != "", "difficulty": mock02Difficulties[id] != "",
			"points": mock02Points[id] != 0, "cases": mock02Cases[id] != nil, "order": mock02Order[id] != nil, "phrases": mock02Phrases[id] != nil,
		} {
			if !ok {
				t.Errorf("%s has no %s row", id, name)
			}
		}
		if _, ok := mock02InitialScores[id]; !ok {
			t.Errorf("%s has no initial score row", id)
		}
		if _, ok := mock02Capabilities[id]; !ok {
			t.Errorf("%s has no capabilities row", id)
		}
	}
}

func TestMock02ContentProblems(t *testing.T) {
	for _, p := range mock02Load(t) {
		t.Run(p.ID, func(t *testing.T) {
			testutil.Equal(t, p.Domain, mock02Domains[p.ID])
			testutil.Equal(t, p.Type, mock02Types[p.ID])
			testutil.Equal(t, p.Difficulty, mock02Difficulties[p.ID])
			testutil.Equal(t, p.Competencies, []string{"Design and build workloads with observable application behavior"})
			testutil.Equal(t, sumPoints([]model.Problem{p}), mock02Points[p.ID])
			for _, c := range p.Criteria {
				testutil.Equal(t, c.Points, 1)
				if !regexp.MustCompile(`\p{Hangul}`).MatchString(c.Feedback) {
					t.Errorf("criterion %s feedback is not Korean: %q", c.ID, c.Feedback)
				}
			}
			var order []string
			for _, c := range p.Criteria {
				order = append(order, c.ID)
			}
			testutil.Equal(t, order, mock02Order[p.ID])
			if !slices.Equal(p.Capabilities, mock02Capabilities[p.ID]) {
				t.Errorf("capabilities = %v, want %v", p.Capabilities, mock02Capabilities[p.ID])
			}
			seeds, err := author.CoveringSeeds(p)
			testutil.NoError(t, err)
			testutil.Equal(t, len(seeds) >= 2, true)
			for _, seed := range seeds {
				f, err := problem.Freeze(p, seed)
				testutil.NoError(t, err)
				if f.Question == "" || len(f.Assets) == 0 {
					t.Fatal("public question and scaffold required")
				}
			}

			// The case set is exactly the table, with the predicted scores.
			want := mock02Cases[p.ID]
			testutil.Equal(t, len(p.Cases), len(want))
			for id, score := range want {
				testutil.Equal(t, caseScore(p, id), score)
			}
			full := mock02Points[p.ID]
			wrong, alternatives := 0, 0
			for id, score := range want {
				if strings.HasPrefix(id, "alternative-") {
					alternatives++
					if score != full {
						t.Errorf("alternative case %s must earn full credit, has %d of %d", id, score, full)
					}
					continue
				}
				wrong++
				if score >= full {
					t.Errorf("wrong case %s earns full credit", id)
				}
			}
			if wrong < 3 || alternatives < 1 {
				t.Errorf("%d wrong and %d alternative cases, want at least 3 and 1", wrong, alternatives)
			}
			testutil.Equal(t, initialBelowMax(p), true)
			testutil.Equal(t, p.InitialScore, mock02InitialScores[p.ID])

			// Every stage vector names every criterion and holds only PASS or
			// FAIL (a validated stage never ends in ERROR); each score is the
			// number of passing criteria.
			vectors := map[string]struct {
				vec   map[string]string
				score int
			}{"initial": {p.InitialExpected, p.InitialScore}}
			for _, c := range p.Cases {
				vectors["case "+c.ID] = struct {
					vec   map[string]string
					score int
				}{c.Expected, c.ExpectedScore}
			}
			for name, v := range vectors {
				testutil.Equal(t, len(v.vec), len(p.Criteria))
				passing := 0
				for _, crit := range p.Criteria {
					switch v.vec[crit.ID] {
					case model.StatusPass:
						passing += crit.Points
					case model.StatusFail:
					default:
						t.Errorf("%s: expected status of criterion %s is %q, want PASS or FAIL (ERROR is never an expected status)", name, crit.ID, v.vec[crit.ID])
					}
				}
				if passing != v.score {
					t.Errorf("%s: %d criteria pass but the expected score is %d", name, passing, v.score)
				}
			}

			// Prerequisites: every depends_on names an earlier criterion, and
			// every http/logs/ready criterion that could meet a blocked Pod
			// sits behind one (checked per package below).
			seen := map[string]bool{}
			for _, c := range p.Criteria {
				for _, d := range c.DependsOn {
					if !seen[d] {
						t.Errorf("criterion %s depends on %s, which is not an earlier criterion", c.ID, d)
					}
				}
				seen[c.ID] = true
			}

			// Jobs have no TTL; private file sources hold no ${.
			groups := [][]model.Action{p.Setup, p.Solution}
			for _, c := range p.Cases {
				groups = append(groups, c.Actions)
			}
			for _, g := range groups {
				for _, a := range g {
					if a.Kind == model.ActionFile {
						src, _ := a.Args["source"].(string)
						if strings.Contains(string(p.Files[src]), "${") {
							t.Errorf("file source %s contains an unrendered ${param}", src)
						}
					}
				}
			}
			for name, b := range p.Files {
				if strings.Contains(string(b), "ttlSecondsAfterFinished") {
					t.Errorf("%s sets ttlSecondsAfterFinished", name)
				}
			}
		})
	}
}

func TestMock02ContentQuestions(t *testing.T) {
	for _, p := range mock02Load(t) {
		t.Run(p.ID, func(t *testing.T) {
			q := string(p.Files[problem.QuestionFile])
			for _, phrase := range mock02Phrases[p.ID] {
				if !strings.Contains(q, phrase) {
					t.Errorf("question lacks the pinned phrase %q", phrase)
				}
			}
			for _, clause := range mock02UngradedClauses {
				if strings.Contains(strings.ToLower(q), clause) {
					t.Errorf("question has the ungraded clause %q", clause)
				}
			}
			testutil.Equal(t, strings.Contains(q, "${namespace}"), true)
			// The explanation is Korean and the question is English.
			hangul := regexp.MustCompile(`\p{Hangul}`)
			if hangul.MatchString(q) {
				t.Error("question must be English")
			}
			e, err := os.ReadFile(filepath.Join(bankRoot, "problems", p.ID, "explanation.ko.md"))
			testutil.NoError(t, err)
			if !hangul.MatchString(string(e)) {
				t.Error("explanation must be Korean")
			}
		})
	}
}

// mock02Group renders a group of actions of the first seed.
func mock02Group(t *testing.T, p model.Problem, label string, actions []model.Action) networkGroup {
	t.Helper()
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	return networkActions(t, p, f, label, actions)
}

func mock02Clone(t *testing.T, o map[string]any) map[string]any {
	t.Helper()
	b, err := json.Marshal(o)
	testutil.NoError(t, err)
	var out map[string]any
	testutil.NoError(t, json.Unmarshal(b, &out))
	return out
}

// mock02Case returns the one object a case applies and the objects it deletes.
func mock02Case(t *testing.T, p model.Problem, id, key string) (map[string]any, []string) {
	t.Helper()
	for _, c := range p.Cases {
		if c.ID == id {
			g := mock02Group(t, p, id, c.Actions)
			obj, ok := g.objs[key]
			if !ok || len(g.order) != 1 {
				t.Fatalf("case %s must apply exactly %s, applies %v", id, key, g.order)
			}
			return obj, g.deleted
		}
	}
	t.Fatalf("%s has no case %s", p.ID, id)
	return nil, nil
}

func mock02Specs(t *testing.T, o map[string]any, path ...string) map[string]any {
	t.Helper()
	return nestedMap(t, o, path...)
}

func mock02Criteria(p model.Problem) map[string]model.Criterion {
	out := map[string]model.Criterion{}
	for _, c := range p.Criteria {
		out[c.ID] = c
	}
	return out
}

const mock02Image = "docker.io/library/busybox:1.37.0"

// job-parallel-001: nothing but a notes ConfigMap exists initially; every
// wrong case is the solution Job with exactly one named mistake.
func TestMock02JobParallelContracts(t *testing.T) {
	p := loadGroup(t, []string{"job-parallel-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-job-parallel-001-a jk-job-parallel-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"ConfigMap/task-notes"})

	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"Job/shred-batch"})
	job := sol.objs["Job/shred-batch"]
	testutil.Equal(t, nestedString(t, job, "metadata", "namespace"), ns)
	spec := mock02Specs(t, job, "spec")
	sameJSON(t, "solution Job fan-out", []any{spec["completions"], spec["parallelism"], spec["backoffLimit"]}, []any{6, 2, 2})
	if _, ok := spec["ttlSecondsAfterFinished"]; ok {
		t.Error("the Job has a TTL")
	}
	pod := mock02Specs(t, job, "spec", "template", "spec")
	testutil.Equal(t, pod["restartPolicy"], any("Never"))
	cs := pod["containers"].([]any)
	testutil.Equal(t, len(cs), 1)
	c := cs[0].(map[string]any)
	testutil.Equal(t, c["name"], any("worker"))
	testutil.Equal(t, c["image"], any(mock02Image))
	testutil.Equal(t, c["imagePullPolicy"], any("Never"))
	sameJSON(t, "solution command", c["command"], []any{"sh", "-c", "echo shredded"})

	// Criteria.
	crit := mock02Criteria(p)
	jobRef := model.ObjectRef{APIVersion: "batch/v1", Kind: "Job", Namespace: "${namespace}", Name: "shred-batch"}
	testutil.Equal(t, crit["job"].Kind, model.CriterionResource)
	testutil.Equal(t, crit["job"].Target, jobRef)
	testutil.Equal(t, crit["fan-out"].Kind, model.CriterionField)
	testutil.Equal(t, crit["fan-out"].Target, jobRef)
	sameJSON(t, "fan-out args", crit["fan-out"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "spec.completions", "equals": 6},
		map[string]any{"path": "spec.parallelism", "equals": 2},
		map[string]any{"path": "spec.backoffLimit", "equals": 2},
	}})
	testutil.Equal(t, crit["fan-out"].DependsOn, []string{"job"})
	testutil.Equal(t, crit["job-completed"].Kind, model.CriterionJob)
	testutil.Equal(t, crit["job-completed"].Target, jobRef)
	sameJSON(t, "job-completed args", crit["job-completed"].Args, map[string]any{"outcome": "complete", "succeeded": 6})
	testutil.Equal(t, crit["job-completed"].DependsOn, []string{"job"})
	testutil.Equal(t, crit["job-output"].Kind, model.CriterionLogs)
	testutil.Equal(t, crit["job-output"].Target, jobRef)
	sameJSON(t, "job-output args", crit["job-output"].Args, map[string]any{"container": "worker", "contains": []any{"shredded"}, "pods": "all", "wait": true})
	testutil.Equal(t, crit["job-output"].DependsOn, []string{"job-completed"})
	testutil.Equal(t, crit["job-completed"].Timeout, 90*time.Second)

	// Cases: the solution Job with exactly one mistake.
	mutations := map[string]func(map[string]any){
		"serial-job":        func(o map[string]any) { o["spec"].(map[string]any)["parallelism"] = 1 },
		"single-completion": func(o map[string]any) { o["spec"].(map[string]any)["completions"] = 1 },
		"default-backoff":   func(o map[string]any) { delete(o["spec"].(map[string]any), "backoffLimit") },
		"wrong-output": func(o map[string]any) {
			mock02Container(o)["command"] = []any{"sh", "-c", "echo done"}
		},
		"failing-job": func(o map[string]any) {
			mock02Container(o)["command"] = []any{"sh", "-c", "exit 1"}
		},
		"alternative-on-failure-retry": func(o map[string]any) {
			o["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["restartPolicy"] = "OnFailure"
			mock02Container(o)["command"] = []any{"sh", "-c", "printf 'shredded\\n'"}
		},
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for id, mutate := range mutations {
		got, deleted := mock02Case(t, p, id, "Job/shred-batch")
		testutil.Equal(t, len(deleted), 0)
		want := mock02Clone(t, job)
		mutate(want)
		sameJSON(t, id, got, want)
	}
}

// mock02Container returns the first container of a Job's Pod template.
func mock02Container(job map[string]any) map[string]any {
	return job["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)
}

// ----------------------------------------------------------- command-args-001

const (
	greeterScript = `while true; do echo "$GREETING, $TARGET!"; echo "release=$RELEASE"; sleep 2; done`
	greeterSetup  = "$GREETING, $TARGET!"
)

func mock02Env(pairs ...string) []any {
	var out []any
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, map[string]any{"name": pairs[i], "value": pairs[i+1]})
	}
	return out
}

// mock02PodContainer returns the container with the given name of a Pod
// (regular containers, or initContainers when init is set).
func mock02PodContainer(t *testing.T, pod map[string]any, init bool, name string) map[string]any {
	t.Helper()
	key := "containers"
	if init {
		key = "initContainers"
	}
	for _, c := range mock02Specs(t, pod, "spec")[key].([]any) {
		if m := c.(map[string]any); m["name"] == name {
			return m
		}
	}
	t.Fatalf("pod has no %s %q", key, name)
	return nil
}

// mock02DeployContainer returns the container `app` of a Deployment.
func mock02DeployContainer(t *testing.T, deploy map[string]any) map[string]any {
	t.Helper()
	return mock02PodContainer(t, map[string]any{"spec": mock02Specs(t, deploy, "spec", "template", "spec")}, false, "app")
}

func TestMock02CommandArgsContracts(t *testing.T) {
	p := loadGroup(t, []string{"command-args-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-command-args-001-a jk-command-args-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	// Setup: the crashing Deployment. Its command is one echo whose argument
	// the shell never sees, so it prints the variable names and exits.
	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"Deployment/greeter"})
	broken := setup.objs["Deployment/greeter"]
	testutil.Equal(t, nestedString(t, broken, "metadata", "namespace"), ns)
	testutil.Equal(t, nestedString(t, broken, "spec", "replicas"), "1")
	bc := mock02DeployContainer(t, broken)
	testutil.Equal(t, bc["image"], any(mock02Image))
	testutil.Equal(t, bc["imagePullPolicy"], any("Never"))
	sameJSON(t, "setup command", bc["command"], []any{"echo", greeterSetup})
	sameJSON(t, "setup env", bc["env"], mock02Env("GREETING", "Hello"))
	if _, ok := bc["args"]; ok {
		t.Error("the setup container already has args")
	}

	// The solution edits the Deployment in place: every case and the
	// solution only add or replace fields of the setup object (server-side
	// apply cannot remove Create-owned fields).
	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"Deployment/greeter"})
	testutil.Equal(t, len(sol.deleted), 0)
	deploy := sol.objs["Deployment/greeter"]
	sc := mock02DeployContainer(t, deploy)
	sameJSON(t, "solution command", sc["command"], []any{"sh", "-c"})
	sameJSON(t, "solution args", sc["args"], []any{greeterScript})
	sameJSON(t, "solution env", sc["env"], mock02Env("GREETING", "Hello", "TARGET", "CKAD", "RELEASE", "v2"))
	testutil.Equal(t, sc["image"], any(mock02Image))
	sameJSON(t, "selector", mock02Specs(t, deploy, "spec", "selector"), mock02Specs(t, broken, "spec", "selector"))

	crit := mock02Criteria(p)
	ref := model.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "${namespace}", Name: "greeter"}
	for _, id := range mock02Order["command-args-001"] {
		testutil.Equal(t, crit[id].Target, ref)
	}
	const cpath = "spec.template.spec.containers[name=app]"
	testutil.Equal(t, crit["env-vars"].Kind, model.CriterionField)
	sameJSON(t, "env-vars args", crit["env-vars"].Args, map[string]any{"fields": []any{
		map[string]any{"path": cpath + ".env[name=GREETING].value", "equals": "Hello"},
		map[string]any{"path": cpath + ".env[name=TARGET].value", "equals": "CKAD"},
		map[string]any{"path": cpath + ".env[name=RELEASE].value", "equals": "v2"},
	}})
	testutil.Equal(t, crit["command-args"].Kind, model.CriterionField)
	sameJSON(t, "command-args args", crit["command-args"].Args, map[string]any{"fields": []any{
		map[string]any{"path": cpath + ".command", "equals": []any{"sh", "-c"}},
		map[string]any{"path": cpath + ".args", "exists": true},
	}})
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	testutil.Equal(t, crit["ready"].Timeout, 60*time.Second)
	for id, line := range map[string]string{"greeting-line": "^Hello, CKAD!$", "release-line": "^release=v2$"} {
		c := crit[id]
		testutil.Equal(t, c.Kind, model.CriterionLogs)
		sameJSON(t, id+" args", c.Args, map[string]any{"container": "app", "matches": []any{line}, "wait": true})
		testutil.Equal(t, c.DependsOn, []string{"ready"})
		testutil.Equal(t, c.Timeout, 30*time.Second)
	}

	mutations := map[string]func(map[string]any){
		"literal-dollar": func(o map[string]any) {
			mock02DeployContainer(t, o)["args"] = []any{`while true; do echo '$GREETING, $TARGET!'; echo 'release=$RELEASE'; sleep 2; done`}
		},
		"release-missing": func(o map[string]any) {
			mock02DeployContainer(t, o)["env"] = mock02Env("GREETING", "Hello", "TARGET", "CKAD")
		},
		"command-only": func(o map[string]any) {
			c := mock02DeployContainer(t, o)
			c["command"] = []any{"sh", "-c", greeterScript}
			delete(c, "args")
		},
		"swapped-order": func(o map[string]any) {
			mock02DeployContainer(t, o)["args"] = []any{`while true; do echo "$TARGET, $GREETING!"; echo "release=$RELEASE"; sleep 2; done`}
		},
		"alternative-printf-args": func(o map[string]any) {
			mock02DeployContainer(t, o)["args"] = []any{`while true; do printf '%s, %s!\nrelease=%s\n' "$GREETING" "$TARGET" "$RELEASE"; sleep 2; done`}
		},
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for id, mutate := range mutations {
		got, deleted := mock02Case(t, p, id, "Deployment/greeter")
		testutil.Equal(t, len(deleted), 0)
		want := mock02Clone(t, deploy)
		mutate(want)
		sameJSON(t, id, got, want)
	}
}

// --------------------------------------------------------- native-sidecar-001

const (
	sidecarScript = `tail -F /var/log/app/app.log | while read -r line; do echo "shipped: $line" >> /var/log/app/shipped.log; done`
	collectorApp  = `n=0; while true; do n=$((n+1)); echo "event $n" | tee -a /var/log/app/app.log; if [ -f /var/log/app/shipped.log ]; then tail -n 1 /var/log/app/shipped.log; fi; sleep 1; done`
)

func TestMock02NativeSidecarContracts(t *testing.T) {
	p := loadGroup(t, []string{"native-sidecar-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-native-sidecar-001-a jk-native-sidecar-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"ConfigMap/task-notes"})

	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"Pod/collector"})
	pod := sol.objs["Pod/collector"]
	testutil.Equal(t, nestedString(t, pod, "metadata", "namespace"), ns)
	app := mock02PodContainer(t, pod, false, "app")
	tail := mock02PodContainer(t, pod, true, "log-tail")
	testutil.Equal(t, tail["restartPolicy"], any("Always"))
	for _, c := range []map[string]any{app, tail} {
		testutil.Equal(t, c["image"], any(mock02Image))
		testutil.Equal(t, c["imagePullPolicy"], any("Never"))
	}
	sameJSON(t, "app command", app["command"], []any{"sh", "-c", collectorApp})
	sameJSON(t, "sidecar command", tail["command"], []any{"sh", "-c", sidecarScript})
	sameJSON(t, "app mounts", app["volumeMounts"], []any{map[string]any{"name": "logs", "mountPath": "/var/log/app"}})
	sameJSON(t, "sidecar mounts", tail["volumeMounts"], []any{map[string]any{"name": "logs", "mountPath": "/var/log/app"}})
	sameJSON(t, "volumes", mock02Specs(t, pod, "spec")["volumes"], []any{map[string]any{"name": "logs", "emptyDir": map[string]any{}}})

	crit := mock02Criteria(p)
	podRef := model.ObjectRef{APIVersion: "v1", Kind: "Pod", Namespace: "${namespace}", Name: "collector"}
	for _, id := range mock02Order["native-sidecar-001"] {
		testutil.Equal(t, crit[id].Target, podRef)
	}
	testutil.Equal(t, crit["pod"].Kind, model.CriterionResource)
	testutil.Equal(t, crit["sidecar-declared"].Kind, model.CriterionField)
	sameJSON(t, "sidecar-declared args", crit["sidecar-declared"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "spec.initContainers[name=log-tail].restartPolicy", "equals": "Always"},
	}})
	testutil.Equal(t, crit["sidecar-declared"].DependsOn, []string{"pod"})
	testutil.Equal(t, crit["shared-volume"].Kind, model.CriterionField)
	sameJSON(t, "shared-volume args", crit["shared-volume"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "spec.volumes[name=logs].emptyDir", "exists": true},
		map[string]any{"path": "spec.containers[name=app].volumeMounts[name=logs].mountPath", "equals": "/var/log/app"},
		map[string]any{"path": "spec.initContainers[name=log-tail].volumeMounts[name=logs].mountPath", "exists": true},
	}})
	testutil.Equal(t, crit["shared-volume"].DependsOn, []string{"pod"})
	testutil.Equal(t, crit["sidecar-running"].Kind, model.CriterionField)
	sameJSON(t, "sidecar-running args", crit["sidecar-running"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "status.initContainerStatuses[name=log-tail].ready", "equals": true},
		map[string]any{"path": "status.initContainerStatuses[name=log-tail].state.running", "exists": true},
	}, "wait": true})
	testutil.Equal(t, crit["sidecar-running"].DependsOn, []string{"sidecar-declared"})
	testutil.Equal(t, crit["sidecar-running"].Timeout, 30*time.Second)
	// A Pod blocked by a plain init container is judged by readiness
	// without a diagnosable cause, so ready waits for the declaration: it
	// FAILs as "prerequisite not satisfied" instead of ERROR.
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	sameJSON(t, "ready args", crit["ready"].Args, map[string]any{"stable_for": "5s"})
	testutil.Equal(t, crit["ready"].DependsOn, []string{"pod", "sidecar-declared"})
	testutil.Equal(t, crit["ready"].Timeout, 90*time.Second)
	for id, line := range map[string]string{"app-events": "^event [0-9]+$", "shipped-lines": "^shipped: event [0-9]+$"} {
		c := crit[id]
		testutil.Equal(t, c.Kind, model.CriterionLogs)
		sameJSON(t, id+" args", c.Args, map[string]any{"container": "app", "matches": []any{line}, "wait": true})
		testutil.Equal(t, c.DependsOn, []string{"ready"})
		testutil.Equal(t, c.Timeout, 45*time.Second)
	}

	mutations := map[string]func(map[string]any){
		// The sidecar is a second regular container, not an init container.
		"classic-sidecar": func(o map[string]any) {
			spec := mock02Specs(t, o, "spec")
			sidecar := mock02PodContainer(t, o, true, "log-tail")
			delete(sidecar, "restartPolicy")
			spec["containers"] = append(spec["containers"].([]any), sidecar)
			delete(spec, "initContainers")
		},
		// A plain init container never finishes, so the app never starts.
		"blocking-init": func(o map[string]any) {
			delete(mock02PodContainer(t, o, true, "log-tail"), "restartPolicy")
		},
		"separate-volumes": func(o map[string]any) {
			spec := mock02Specs(t, o, "spec")
			mock02PodContainer(t, o, true, "log-tail")["volumeMounts"] = []any{map[string]any{"name": "scratch", "mountPath": "/var/log/app"}}
			spec["volumes"] = append(spec["volumes"].([]any), map[string]any{"name": "scratch", "emptyDir": map[string]any{}})
		},
		"wrong-file": func(o map[string]any) {
			mock02PodContainer(t, o, true, "log-tail")["command"] = []any{"sh", "-c", strings.ReplaceAll(sidecarScript, "app.log", "other.log")}
		},
		"alternative-sidecar-mount-at-data": func(o map[string]any) {
			c := mock02PodContainer(t, o, true, "log-tail")
			c["volumeMounts"] = []any{map[string]any{"name": "logs", "mountPath": "/data"}}
			c["command"] = []any{"sh", "-c", strings.ReplaceAll(sidecarScript, "/var/log/app", "/data")}
		},
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for id, mutate := range mutations {
		got, deleted := mock02Case(t, p, id, "Pod/collector")
		testutil.Equal(t, len(deleted), 0)
		want := mock02Clone(t, pod)
		mutate(want)
		sameJSON(t, id, got, want)
	}
}

// ------------------------------------------------------------------ coverage

// TestMock02ContentCoverage pins the design-build-2 group of
// curriculum/coverage.yaml and the global totals after this task.
func TestMock02ContentCoverage(t *testing.T) {
	found := 0
	for _, g := range readCoverageGroups(t) {
		if g.ID != "design-build-2" {
			continue
		}
		found++
		testutil.Equal(t, g.Domain, model.DomainDesignBuild)
		testutil.Equal(t, g.Count, 3)
		testutil.Equal(t, g.Points, 16)
		testutil.Equal(t, g.Problems, mock02DesignBuildIDs)
	}
	testutil.Equal(t, found, 1)
}

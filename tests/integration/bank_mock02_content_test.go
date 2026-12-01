//go:build linux

package integration

import (
	"encoding/base64"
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
	"k8s.io/apimachinery/pkg/api/resource"
)

// The 13 new problems of mock-02 are added by Tasks 2 to 6. Each task appends
// its IDs to mock02IDs and its rows to the tables below.
//
//	Task 2 (design-build): job-parallel-001, command-args-001, native-sidecar-001
//	Task 3 (deployment):   helm-rollback-001, recreate-strategy-001
//	Task 4 (observability): logs-hunt-001, scheduling-fix-001

// mock02IDs lists every mock-02 problem written so far, in task order.
var mock02IDs = []string{"job-parallel-001", "command-args-001", "native-sidecar-001", "helm-rollback-001", "recreate-strategy-001", "logs-hunt-001", "scheduling-fix-001"}

// mock02DesignBuildIDs is the design-build-2 coverage group.
var mock02DesignBuildIDs = []string{"job-parallel-001", "command-args-001", "native-sidecar-001"}

// mock02DeploymentIDs is the deployment-2 coverage group.
var mock02DeploymentIDs = []string{"helm-rollback-001", "recreate-strategy-001"}

// mock02ObservabilityIDs is the observability-2 coverage group.
var mock02ObservabilityIDs = []string{"logs-hunt-001", "scheduling-fix-001"}

const (
	mock02DesignBuildCompetency = "Design and build workloads with observable application behavior"
	mock02DeploymentCompetency  = "Deploy applications with observable release and rollout goals"
	mock02LogsCompetency        = "Search container logs to locate a failing component"
	mock02SchedulingCompetency  = "Diagnose Pending Pods from events and scheduling constraints"
)

// mock02Competencies pins each package's competency list.
var mock02Competencies = map[string]string{
	"job-parallel-001":      mock02DesignBuildCompetency,
	"command-args-001":      mock02DesignBuildCompetency,
	"native-sidecar-001":    mock02DesignBuildCompetency,
	"helm-rollback-001":     mock02DeploymentCompetency,
	"recreate-strategy-001": mock02DeploymentCompetency,
	"logs-hunt-001":         mock02LogsCompetency,
	"scheduling-fix-001":    mock02SchedulingCompetency,
}

var mock02Domains = map[string]string{
	"job-parallel-001":      model.DomainDesignBuild,
	"command-args-001":      model.DomainDesignBuild,
	"native-sidecar-001":    model.DomainDesignBuild,
	"helm-rollback-001":     model.DomainDeployment,
	"recreate-strategy-001": model.DomainDeployment,
	"logs-hunt-001":         model.DomainObservability,
	"scheduling-fix-001":    model.DomainObservability,
}

var mock02Types = map[string]string{
	"job-parallel-001":      "build",
	"command-args-001":      "modify",
	"native-sidecar-001":    "build",
	"helm-rollback-001":     "troubleshoot",
	"recreate-strategy-001": "modify",
	"logs-hunt-001":         "troubleshoot",
	"scheduling-fix-001":    "troubleshoot",
}

var mock02Difficulties = map[string]string{
	"job-parallel-001":      "easy",
	"command-args-001":      "easy",
	"native-sidecar-001":    "hard",
	"helm-rollback-001":     "medium",
	"recreate-strategy-001": "medium",
	"logs-hunt-001":         "easy",
	"scheduling-fix-001":    "medium",
}

var mock02Points = map[string]int{
	"job-parallel-001":      4,
	"command-args-001":      5,
	"native-sidecar-001":    7,
	"helm-rollback-001":     7,
	"recreate-strategy-001": 8,
	"logs-hunt-001":         3,
	"scheduling-fix-001":    7,
}

// mock02InitialScores pins the score of the untouched environment.
var mock02InitialScores = map[string]int{
	"job-parallel-001":      0,
	"command-args-001":      0,
	"native-sidecar-001":    0,
	"helm-rollback-001":     0,
	"recreate-strategy-001": 1,
	"logs-hunt-001":         0,
	"scheduling-fix-001":    0,
}

var mock02Capabilities = map[string][]string{
	"job-parallel-001":      nil,
	"command-args-001":      nil,
	"native-sidecar-001":    nil,
	"helm-rollback-001":     nil,
	"recreate-strategy-001": nil,
	"logs-hunt-001":         nil,
	"scheduling-fix-001":    nil,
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
	"helm-rollback-001": {
		"edit-live-only":      5,
		"reinstall":           6,
		"no-notes":            5,
		"wrong-bad-key":       6,
		"notes-only":          2,
		"alternative-upgrade": 7,
	},
	"recreate-strategy-001": {
		"rolling-strategy":         7,
		"no-change-cause":          7,
		"not-scaled":               5,
		"still-v1":                 6,
		"default-history":          7,
		"alternative-echo-command": 8,
	},
	"logs-hunt-001": {
		"decoy-pod":                2,
		"default-container":        2,
		"wrong-trace":              2,
		"pod-only":                 1,
		"alternative-loose-format": 3,
	},
	"scheduling-fix-001": {
		"selector-only":                 3,
		"requests-only":                 4,
		"memory-too-large":              4,
		"selector-removed":              4,
		"wrong-reason":                  6,
		"no-answer-file":                5,
		"alternative-recreated":         7,
		"alternative-equivalent-values": 7,
	},
}

// mock02Order pins each package's criteria, in order.
var mock02Order = map[string][]string{
	"job-parallel-001":      {"job", "fan-out", "job-completed", "job-output"},
	"command-args-001":      {"env-vars", "command-args", "ready", "greeting-line", "release-line"},
	"native-sidecar-001":    {"pod", "sidecar-declared", "shared-volume", "sidecar-running", "ready", "app-events", "shipped-lines"},
	"helm-rollback-001":     {"release-restored", "release-values", "live-config", "ready", "output", "good-revision", "bad-key"},
	"recreate-strategy-001": {"deployment", "strategy", "replicas", "new-version", "change-cause", "history-limit", "ready", "output"},
	"logs-hunt-001":         {"pod", "container", "trace"},
	"scheduling-fix-001":    {"node-selector", "cpu-request", "memory-request", "ready", "started", "event-reason", "event-cause"},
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
	"helm-rollback-001": {
		"Helm release `ledger`",
		"Deployment `ledger-web`",
		"revision 1 worked",
		"Do not uninstall the release",
		"latest revision is 3 or higher",
		"`mode: stable` and `keepalive: 1h`",
		"`MODE=stable` and `KEEPALIVE=1h`",
		"2 replicas",
		"10 seconds (60-second limit)",
		"`mode=stable keepalive=1h`",
		"`notes.txt` in your workspace",
		"`good_revision=<number>`",
		"`bad_key=<name>`",
		"Release objects are not checked",
		"Each requirement is worth 1 point",
	},
	"recreate-strategy-001": {
		"Deployment `pulse`",
		"`APP_VERSION`",
		"`Recreate` strategy",
		"`rollingUpdate` block",
		"`APP_VERSION=v2`",
		"`kubernetes.io/change-cause: release v2 with Recreate`",
		"3 replicas",
		"`revisionHistoryLimit: 3`",
		"10 seconds (60-second limit)",
		"`version=v2`",
		"Each requirement is worth 1 point",
	},
	"logs-hunt-001": {
		"Four Pods run in `${namespace}`",
		"`catalog`, `payments`, `shipping` and `gateway`",
		"two containers",
		"`ledger write failed`",
		"`answers/hunt.txt`",
		"`pod=<Pod name>`",
		"`container=<container name>`",
		"`trace=<value>`",
		"after `trace=` on that same log line",
		"Each requirement is worth 1 point",
	},
	"scheduling-fix-001": {
		"Deployment `reports`",
		"2 replicas of container `app`",
		"stay Pending",
		"`FailedScheduling` event",
		"for the Pods as provided",
		"`answers/scheduling.txt`",
		"line 1 is the event's Reason (one word)",
		"line 2 is the part of the event message that names the Pod constraint",
		"`nodeSelector` on the label `kubernetes.io/os`",
		"`100m` CPU and `64Mi` memory",
		"10 seconds (90-second limit)",
		"`report-runner started`",
		"30-second limit",
		"only when the `nodeSelector` and both requests are right",
		"Each requirement is worth 1 point",
	},
}

// mock02UngradedClauses may appear in no question: a "do not change X"
// sentence is written only when it is graded, and none of these packages
// grades one.
var mock02UngradedClauses = []string{"do not change", "must not change", "keep the", "leave the", "unchanged"}

// mock02GradedClauses are the "do not X" sentences a question may carry
// because a criterion grades them: problem ID -> clause -> the criterion that
// grades it. Any "do not" sentence outside this table fails
// TestMock02ContentQuestions, and an entry that is missing from its question
// fails it too.
var mock02GradedClauses = map[string]map[string]string{
	"helm-rollback-001": {"Do not uninstall the release": "release-restored"},
}

func mock02Load(t *testing.T) []model.Problem {
	t.Helper()
	return loadGroup(t, mock02IDs)
}

// The tables describe exactly the packages in mock02IDs.
func TestMock02ContentTables(t *testing.T) {
	for _, table := range []int{len(mock02Competencies), len(mock02Domains), len(mock02Types), len(mock02Difficulties), len(mock02Points),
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
			testutil.Equal(t, p.Competencies, []string{mock02Competencies[p.ID]})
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
			// A "do not" sentence is allowed only when a criterion grades it.
			crit := mock02Criteria(p)
			for _, sentence := range regexp.MustCompile(`[^.]*\b[Dd]o not\b[^.]*\.`).FindAllString(q, -1) {
				graded := false
				for clause, id := range mock02GradedClauses[p.ID] {
					if strings.Contains(sentence, clause) {
						graded = true
						if _, ok := crit[id]; !ok {
							t.Errorf("graded clause %q names the missing criterion %s", clause, id)
						}
					}
				}
				if !graded {
					t.Errorf("question has the ungraded sentence %q", strings.TrimSpace(sentence))
				}
			}
			for clause := range mock02GradedClauses[p.ID] {
				if !strings.Contains(q, clause) {
					t.Errorf("question lacks the graded clause %q", clause)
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

// ----------------------------------------------------------- helm-rollback-001

// mock02Release decodes the release record of a Helm release Secret: the
// Secret data holds base64 of Helm's own base64 of the release JSON.
func mock02Release(t *testing.T, secret map[string]any) map[string]any {
	t.Helper()
	outer, err := base64.StdEncoding.DecodeString(nestedString(t, secret, "data", "release"))
	testutil.NoError(t, err)
	inner, err := base64.StdEncoding.DecodeString(string(outer))
	testutil.NoError(t, err)
	var rel map[string]any
	testutil.NoError(t, json.Unmarshal(inner, &rel))
	return rel
}

// mock02Steps renders an action list for the helm-rollback-001 contracts:
// apply and delete-owned actions through the real decoder (the applied
// objects are returned by key), file and helm actions as declared text.
func mock02Steps(t *testing.T, p model.Problem, actions []model.Action) ([]string, map[string]map[string]any) {
	t.Helper()
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	var steps []string
	objs := map[string]map[string]any{}
	for _, a := range actions {
		switch a.Kind {
		case model.ActionApply, model.ActionDeleteOwned:
			g := networkActions(t, p, f, string(a.Kind), []model.Action{a})
			for _, key := range g.order {
				steps = append(steps, "apply "+key)
				objs[key] = g.objs[key]
			}
			for _, key := range g.deleted {
				steps = append(steps, "delete "+key)
			}
		case model.ActionFile:
			steps = append(steps, fmt.Sprintf("file %v <= %v", a.Args["path"], a.Args["source"]))
		case model.ActionHelm:
			steps = append(steps, fmt.Sprintf("helm %v %v %v values=%v", a.Args["operation"], a.Args["release"], a.Args["chart"], a.Args["values"]))
		default:
			t.Fatalf("unexpected action kind %s", a.Kind)
		}
	}
	return steps, objs
}

func mock02Container0(t *testing.T, deploy map[string]any) map[string]any {
	t.Helper()
	return mock02Specs(t, deploy, "spec", "template", "spec")["containers"].([]any)[0].(map[string]any)
}

func TestMock02HelmRollbackContracts(t *testing.T) {
	p := loadGroup(t, []string{"helm-rollback-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-helm-rollback-001-a jk-helm-rollback-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	// The provided chart is the chart inside every release record.
	chartTemplate := string(p.Files["setup/provided/chart/templates/deployment.yaml"])
	chartValues := string(p.Files["setup/provided/chart/values.yaml"])
	chartYAML := string(p.Files["setup/provided/chart/Chart.yaml"])
	for _, want := range []string{"name: ledger-chart", "version: 0.1.0"} {
		if !strings.Contains(chartYAML, want) {
			t.Errorf("Chart.yaml lacks %q", want)
		}
	}
	for _, want := range []string{"mode: stable", "keepalive: 1h", "image: " + mock02Image} {
		if !strings.Contains(chartValues, want) {
			t.Errorf("chart values.yaml lacks %q", want)
		}
	}

	// checkRecord pins one release record: label and JSON agree, the chart is
	// the provided one, apply_method is client-side (Helm 4's server-side
	// apply conflicts with the field manager that created the objects), and
	// there is no namespace (a record cannot carry the seed's namespace).
	checkRecord := func(label string, secret map[string]any, version int, status, description string, config map[string]any) {
		t.Helper()
		testutil.Equal(t, nestedString(t, secret, "metadata", "namespace"), ns)
		testutil.Equal(t, nestedString(t, secret, "type"), "helm.sh/release.v1")
		testutil.Equal(t, nestedString(t, secret, "metadata", "name"), fmt.Sprintf("sh.helm.release.v1.ledger.v%d", version))
		sameJSON(t, label+" labels", nestedMap(t, secret, "metadata", "labels"),
			map[string]any{"name": "ledger", "owner": "helm", "status": status, "version": fmt.Sprint(version)})
		rel := mock02Release(t, secret)
		testutil.Equal(t, rel["name"], any("ledger"))
		sameJSON(t, label+" version", rel["version"], version)
		testutil.Equal(t, rel["apply_method"], any("csa"))
		if _, ok := rel["namespace"]; ok {
			t.Errorf("%s record carries a namespace", label)
		}
		info := rel["info"].(map[string]any)
		testutil.Equal(t, info["status"], any(status))
		testutil.Equal(t, info["description"], any(description))
		if config == nil {
			if _, ok := rel["config"]; ok {
				t.Errorf("%s record has a config", label)
			}
		} else {
			sameJSON(t, label+" config", rel["config"], config)
		}
		ch := rel["chart"].(map[string]any)
		sameJSON(t, label+" chart", ch["metadata"], map[string]any{"name": "ledger-chart", "version": "0.1.0", "apiVersion": "v2", "type": "application"})
		sameJSON(t, label+" chart values", ch["values"], map[string]any{"image": mock02Image, "keepalive": "1h", "mode": "stable"})
		tpl := ch["templates"].([]any)
		testutil.Equal(t, len(tpl), 1)
		data, err := base64.StdEncoding.DecodeString(tpl[0].(map[string]any)["data"].(string))
		testutil.NoError(t, err)
		testutil.Equal(t, string(data), chartTemplate)
		manifest := rel["manifest"].(string)
		testutil.Equal(t, strings.Contains(manifest, "name: ledger-web"), true)
		if config != nil && config["keepalive"] == "forever" {
			testutil.Equal(t, strings.Contains(manifest, "value: \"forever\""), true)
		} else {
			testutil.Equal(t, strings.Contains(manifest, "value: \"1h\""), true)
		}
	}
	liveDeployment := func(label string, d map[string]any, keepalive string) {
		t.Helper()
		testutil.Equal(t, nestedString(t, d, "metadata", "namespace"), ns)
		sameJSON(t, label+" annotations", nestedMap(t, d, "metadata", "annotations"),
			map[string]any{"meta.helm.sh/release-name": "ledger", "meta.helm.sh/release-namespace": ""})
		sameJSON(t, label+" labels", nestedMap(t, d, "metadata", "labels"), map[string]any{"app.kubernetes.io/managed-by": "Helm"})
		testutil.Equal(t, nestedString(t, d, "spec", "replicas"), "2")
		c := mock02Container0(t, d)
		testutil.Equal(t, c["name"], any("web"))
		testutil.Equal(t, c["image"], any(mock02Image))
		testutil.Equal(t, c["imagePullPolicy"], any("Never"))
		sameJSON(t, label+" env", c["env"], mock02Env("MODE", "stable", "KEEPALIVE", keepalive))
		sameJSON(t, label+" command", c["command"], []any{"sh", "-c", `printf "mode=%s keepalive=%s\n" "$MODE" "$KEEPALIVE"; exec sleep "$KEEPALIVE"`})
	}

	// Setup: revision 1 (defaults) superseded, revision 2 (keepalive forever)
	// deployed, and the Deployment of revision 2 whose Pods crash.
	steps, setup := mock02Steps(t, p, p.Setup)
	testutil.Equal(t, steps, []string{"apply Secret/sh.helm.release.v1.ledger.v1", "apply Secret/sh.helm.release.v1.ledger.v2", "apply Deployment/ledger-web"})
	checkRecord("setup v1", setup["Secret/sh.helm.release.v1.ledger.v1"], 1, "superseded", "Install complete", nil)
	checkRecord("setup v2", setup["Secret/sh.helm.release.v1.ledger.v2"], 2, "deployed", "Upgrade complete", map[string]any{"keepalive": "forever"})
	liveDeployment("setup", setup["Deployment/ledger-web"], "forever")

	// Solution: what `helm rollback ledger 1` leaves behind (revision 2
	// superseded, revision 3 deployed with revision 1's config) and the
	// restored Deployment, then the notes.
	steps, sol := mock02Steps(t, p, p.Solution)
	testutil.Equal(t, steps, []string{"apply Secret/sh.helm.release.v1.ledger.v2", "apply Secret/sh.helm.release.v1.ledger.v3", "apply Deployment/ledger-web", "file notes.txt <= solution/notes.txt"})
	checkRecord("solution v2", sol["Secret/sh.helm.release.v1.ledger.v2"], 2, "superseded", "Upgrade complete", map[string]any{"keepalive": "forever"})
	checkRecord("solution v3", sol["Secret/sh.helm.release.v1.ledger.v3"], 3, "deployed", "Rollback to 1", nil)
	liveDeployment("solution", sol["Deployment/ledger-web"], "1h")
	testutil.Equal(t, string(p.Files["solution/notes.txt"]), "good_revision=1\nbad_key=keepalive\n")
	testutil.Equal(t, string(p.Files["cases/notes-wrong-key.txt"]), "good_revision=1\nbad_key=mode\n")

	// Criteria.
	crit := mock02Criteria(p)
	dep := model.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "${namespace}", Name: "ledger-web"}
	for _, id := range []string{"release-restored", "release-values"} {
		testutil.Equal(t, crit[id].Kind, model.CriterionHelm)
		testutil.Equal(t, crit[id].Timeout, 60*time.Second)
	}
	sameJSON(t, "release-restored args", crit["release-restored"].Args, map[string]any{
		"release": "ledger", "status": "deployed", "chart": map[string]any{"name": "ledger-chart", "version": "0.1.0"}, "min_revision": 3, "objects": false})
	sameJSON(t, "release-values args", crit["release-values"].Args, map[string]any{
		"release": "ledger", "all_values": true, "objects": false,
		"values": []any{map[string]any{"path": "mode", "equals": "stable"}, map[string]any{"path": "keepalive", "equals": "1h"}}})
	testutil.Equal(t, crit["live-config"].Kind, model.CriterionField)
	testutil.Equal(t, crit["live-config"].Target, dep)
	sameJSON(t, "live-config args", crit["live-config"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "spec.template.spec.containers[name=web].env[name=MODE].value", "equals": "stable"},
		map[string]any{"path": "spec.template.spec.containers[name=web].env[name=KEEPALIVE].value", "equals": "1h"},
	}})
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	testutil.Equal(t, crit["ready"].Target, dep)
	sameJSON(t, "ready args", crit["ready"].Args, map[string]any{"replicas": 2})
	testutil.Equal(t, crit["ready"].Timeout, 60*time.Second)
	testutil.Equal(t, crit["output"].Kind, model.CriterionLogs)
	testutil.Equal(t, crit["output"].Target, dep)
	sameJSON(t, "output args", crit["output"].Args, map[string]any{"container": "web", "pods": "all", "matches": []any{"(?m)^mode=stable keepalive=1h$"}, "wait": true})
	testutil.Equal(t, crit["output"].DependsOn, []string{"ready"})
	for id, line := range map[string]string{"good-revision": "^good_revision=1$", "bad-key": "^bad_key=keepalive$"} {
		testutil.Equal(t, crit[id].Kind, model.CriterionFile)
		sameJSON(t, id+" args", crit[id].Args, map[string]any{"path": "notes.txt", "format": "text", "matches": []any{line}})
	}

	// Cases: each differs from the solution in exactly its named mistake.
	ok := []string{"apply Secret/sh.helm.release.v1.ledger.v2", "apply Secret/sh.helm.release.v1.ledger.v3", "apply Deployment/ledger-web"}
	notes := "file notes.txt <= solution/notes.txt"
	caseSteps := map[string][]string{
		"edit-live-only":      {"apply Deployment/ledger-web", notes},
		"no-notes":            ok,
		"wrong-bad-key":       append(slices.Clone(ok), "file notes.txt <= cases/notes-wrong-key.txt"),
		"notes-only":          {notes},
		"alternative-upgrade": append(slices.Clone(ok), notes),
		"reinstall": {"delete Deployment/ledger-web", "delete Secret/sh.helm.release.v1.ledger.v1", "delete Secret/sh.helm.release.v1.ledger.v2",
			"apply Secret/sh.helm.release.v1.ledger.v1", "apply Deployment/ledger-web", notes},
	}
	testutil.Equal(t, len(caseSteps), len(p.Cases))
	for _, c := range p.Cases {
		got, objs := mock02Steps(t, p, c.Actions)
		testutil.Equal(t, got, caseSteps[c.ID])
		// Every Deployment a case applies is the solution Deployment; every
		// release record a case applies is the solution's, except that the
		// alternative upgrade has its own.
		if d, applied := objs["Deployment/ledger-web"]; applied {
			sameJSON(t, c.ID+" Deployment", d, sol["Deployment/ledger-web"])
		}
		if c.ID == "reinstall" {
			checkRecord("reinstall v1", objs["Secret/sh.helm.release.v1.ledger.v1"], 1, "deployed", "Install complete", nil)
		}
		for _, v := range []string{"v2", "v3"} {
			key := "Secret/sh.helm.release.v1.ledger." + v
			if s, applied := objs[key]; applied && c.ID != "alternative-upgrade" {
				sameJSON(t, c.ID+" "+v, s, sol[key])
			}
		}
		if c.ID == "alternative-upgrade" {
			checkRecord("alternative v2", objs["Secret/sh.helm.release.v1.ledger.v2"], 2, "superseded", "Upgrade complete", map[string]any{"keepalive": "forever"})
			checkRecord("alternative v3", objs["Secret/sh.helm.release.v1.ledger.v3"], 3, "deployed", "Upgrade complete", map[string]any{"keepalive": "1h"})
		}
	}
}

// --------------------------------------------------------- recreate-strategy-001

func TestMock02RecreateStrategyContracts(t *testing.T) {
	p := loadGroup(t, []string{"recreate-strategy-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-recreate-strategy-001-a jk-recreate-strategy-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)
	const (
		printVersion = `printf "version=%s\n" "$APP_VERSION"; exec sleep 3600`
		changeCause  = "release v2 with Recreate"
	)

	// Setup: a healthy v1 Deployment with an explicit rollingUpdate block.
	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"Deployment/pulse"})
	old := setup.objs["Deployment/pulse"]
	testutil.Equal(t, nestedString(t, old, "metadata", "namespace"), ns)
	testutil.Equal(t, nestedString(t, old, "spec", "replicas"), "1")
	sameJSON(t, "setup strategy", mock02Specs(t, old, "spec", "strategy"),
		map[string]any{"type": "RollingUpdate", "rollingUpdate": map[string]any{"maxSurge": 1, "maxUnavailable": 0}})
	if _, ok := mock02Specs(t, old, "metadata")["annotations"]; ok {
		t.Error("the setup Deployment already has annotations")
	}
	if _, ok := mock02Specs(t, old, "spec")["revisionHistoryLimit"]; ok {
		t.Error("the setup Deployment already has a revisionHistoryLimit")
	}
	oc := mock02DeployContainer(t, old)
	testutil.Equal(t, oc["image"], any(mock02Image))
	testutil.Equal(t, oc["imagePullPolicy"], any("Never"))
	sameJSON(t, "setup env", oc["env"], mock02Env("APP_VERSION", "v1"))
	sameJSON(t, "setup command", oc["command"], []any{"sh", "-c", printVersion})

	// Solution: the whole Deployment is replaced (delete-owned, then apply),
	// because a Create-owned rollingUpdate block cannot be removed by apply.
	solution := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, solution.order, []string{"Deployment/pulse"})
	testutil.Equal(t, solution.deleted, []string{"Deployment/pulse"})
	deploy := solution.objs["Deployment/pulse"]
	testutil.Equal(t, nestedString(t, deploy, "metadata", "namespace"), ns)
	sameJSON(t, "solution annotations", mock02Specs(t, deploy, "metadata")["annotations"], map[string]any{"kubernetes.io/change-cause": changeCause})
	sameJSON(t, "solution strategy", mock02Specs(t, deploy, "spec", "strategy"), map[string]any{"type": "Recreate"})
	testutil.Equal(t, nestedString(t, deploy, "spec", "replicas"), "3")
	testutil.Equal(t, nestedString(t, deploy, "spec", "revisionHistoryLimit"), "3")
	sameJSON(t, "selector", mock02Specs(t, deploy, "spec", "selector"), mock02Specs(t, old, "spec", "selector"))
	sc := mock02DeployContainer(t, deploy)
	testutil.Equal(t, sc["image"], any(mock02Image))
	sameJSON(t, "solution env", sc["env"], mock02Env("APP_VERSION", "v2"))
	sameJSON(t, "solution command", sc["command"], []any{"sh", "-c", printVersion})

	crit := mock02Criteria(p)
	ref := model.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "${namespace}", Name: "pulse"}
	for _, id := range mock02Order["recreate-strategy-001"] {
		testutil.Equal(t, crit[id].Target, ref)
	}
	testutil.Equal(t, crit["deployment"].Kind, model.CriterionResource)
	fields := map[string]map[string]any{
		"strategy":      {"path": "spec.strategy.type", "equals": "Recreate"},
		"replicas":      {"path": "spec.replicas", "equals": 3},
		"new-version":   {"path": "spec.template.spec.containers[name=app].env[name=APP_VERSION].value", "equals": "v2"},
		"change-cause":  {"path": "metadata.annotations['kubernetes.io/change-cause']", "equals": changeCause},
		"history-limit": {"path": "spec.revisionHistoryLimit", "equals": 3},
	}
	for id, field := range fields {
		testutil.Equal(t, crit[id].Kind, model.CriterionField)
		sameJSON(t, id+" args", crit[id].Args, map[string]any{"fields": []any{field}})
		testutil.Equal(t, crit[id].DependsOn, []string{"deployment"})
	}
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	sameJSON(t, "ready args", crit["ready"].Args, map[string]any{"replicas": 3})
	testutil.Equal(t, crit["ready"].DependsOn, []string{"deployment"})
	testutil.Equal(t, crit["ready"].Timeout, 60*time.Second)
	testutil.Equal(t, crit["output"].Kind, model.CriterionLogs)
	sameJSON(t, "output args", crit["output"].Args, map[string]any{"container": "app", "pods": "all", "matches": []any{"(?m)^version=v2$"}, "wait": true})
	testutil.Equal(t, crit["output"].DependsOn, []string{"ready"})

	// Cases: the solution Deployment with exactly one mistake, each replacing
	// the whole Deployment like the solution does.
	mutations := map[string]func(map[string]any){
		"rolling-strategy": func(o map[string]any) { delete(mock02Specs(t, o, "spec"), "strategy") },
		"no-change-cause":  func(o map[string]any) { delete(mock02Specs(t, o, "metadata"), "annotations") },
		"not-scaled":       func(o map[string]any) { mock02Specs(t, o, "spec")["replicas"] = 1 },
		"still-v1":         func(o map[string]any) { mock02DeployContainer(t, o)["env"] = mock02Env("APP_VERSION", "v1") },
		"default-history":  func(o map[string]any) { delete(mock02Specs(t, o, "spec"), "revisionHistoryLimit") },
		"alternative-echo-command": func(o map[string]any) {
			mock02DeployContainer(t, o)["command"] = []any{"sh", "-c", `echo "version=$APP_VERSION"; exec sleep 3600`}
		},
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for id, mutate := range mutations {
		got, del := mock02Case(t, p, id, "Deployment/pulse")
		testutil.Equal(t, del, []string{"Deployment/pulse"})
		want := mock02Clone(t, deploy)
		mutate(want)
		sameJSON(t, id, got, want)
	}
}

// ------------------------------------------------------------ answer files

// mock02AnswerText returns the text the last file action of actions writes to
// path, and whether any did.
func mock02AnswerText(p model.Problem, actions []model.Action, path string) (string, bool) {
	text, found := "", false
	for _, a := range actions {
		if a.Kind == model.ActionFile && a.Args["path"] == path {
			src, _ := a.Args["source"].(string)
			text, found = string(p.Files[src]), true
		}
	}
	return text, found
}

// mock02FileVerdict grades text the way the file checker grades a text
// criterion with matches: every RE2 pattern, in multi-line mode, must match.
func mock02FileVerdict(t *testing.T, c model.Criterion, text string, found bool) string {
	t.Helper()
	testutil.Equal(t, c.Kind, model.CriterionFile)
	if !found {
		return model.StatusFail
	}
	patterns, _ := c.Args["matches"].([]any)
	if len(patterns) == 0 {
		t.Fatalf("criterion %s has no matches", c.ID)
	}
	for _, pat := range patterns {
		if !regexp.MustCompile("(?m)" + pat.(string)).MatchString(text) {
			return model.StatusFail
		}
	}
	return model.StatusPass
}

// mock02CheckAnswerFiles proves, for every file criterion of p on path:
// the solution text passes, the same text with CRLF line endings and trailing
// blanks (a Windows editor) still passes, and every case's expected status
// equals what its answer text earns. Cases that do not write the file are
// graded as absent.
func mock02CheckAnswerFiles(t *testing.T, p model.Problem, path string, solution []model.Action) {
	t.Helper()
	sol, found := mock02AnswerText(p, solution, path)
	testutil.Equal(t, found, true)
	crlf := strings.ReplaceAll(sol, "\n", "  \t\r\n")
	for _, c := range p.Criteria {
		if c.Kind != model.CriterionFile {
			continue
		}
		testutil.Equal(t, c.Args["path"], any(path))
		testutil.Equal(t, c.Args["format"], any("text"))
		testutil.Equal(t, c.DependsOn == nil, true)
		testutil.Equal(t, mock02FileVerdict(t, c, sol, true), model.StatusPass)
		testutil.Equal(t, mock02FileVerdict(t, c, crlf, true), model.StatusPass)
		testutil.Equal(t, mock02FileVerdict(t, c, "", false), model.StatusFail)
		testutil.Equal(t, p.InitialExpected[c.ID], model.StatusFail)
		for _, cs := range p.Cases {
			text, wrote := mock02AnswerText(p, cs.Actions, path)
			if got := mock02FileVerdict(t, c, text, wrote); got != cs.Expected[c.ID] {
				t.Errorf("case %s criterion %s: answer text earns %s, expected %s", cs.ID, c.ID, got, cs.Expected[c.ID])
			}
		}
	}
}

// ------------------------------------------------------------ logs-hunt-001

const logsHuntErrorLine = "ledger write failed"

func TestMock02LogsHuntContracts(t *testing.T) {
	p := loadGroup(t, []string{"logs-hunt-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-logs-hunt-001-a jk-logs-hunt-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)
	testutil.Equal(t, p.Scope.Namespaces == nil, true)

	// Setup: four bare Pods (fixed names), two containers each, all running.
	steps, setup := mock02Steps(t, p, p.Setup)
	testutil.Equal(t, steps, []string{"apply Pod/catalog", "apply Pod/payments", "apply Pod/shipping", "apply Pod/gateway"})
	second := map[string]string{"catalog": "cache", "payments": "reconciler", "shipping": "exporter", "gateway": "proxy"}
	scripts := map[string]string{} // "pod/container" -> script
	for name, other := range second {
		pod := setup["Pod/"+name]
		testutil.Equal(t, nestedString(t, pod, "metadata", "namespace"), ns)
		if _, ok := mock02Specs(t, pod, "metadata")["annotations"]; ok {
			t.Errorf("Pod %s has annotations: a default-container annotation would hide the trap", name)
		}
		cs := mock02Specs(t, pod, "spec")["containers"].([]any)
		testutil.Equal(t, len(cs), 2)
		for i, want := range []string{"api", other} {
			c := cs[i].(map[string]any)
			testutil.Equal(t, c["name"], any(want))
			testutil.Equal(t, c["image"], any(mock02Image))
			testutil.Equal(t, c["imagePullPolicy"], any("Never"))
			cmd := c["command"].([]any)
			testutil.Equal(t, len(cmd), 3)
			testutil.Equal(t, cmd[0], any("sh"))
			testutil.Equal(t, cmd[1], any("-c"))
			scripts[name+"/"+want] = cmd[2].(string)
		}
	}

	// Exactly one container logs the target line: payments/reconciler, whose
	// line carries trace=7f3c91. The decoys are near misses.
	var hits []string
	for k, s := range scripts {
		if strings.Contains(s, logsHuntErrorLine) {
			hits = append(hits, k)
		}
	}
	testutil.Equal(t, hits, []string{"payments/reconciler"})
	testutil.Equal(t, strings.Count(scripts["payments/reconciler"], logsHuntErrorLine), 1)
	testutil.Equal(t, strings.Contains(scripts["payments/reconciler"], "ERROR "+logsHuntErrorLine+" trace=7f3c91 "), true)
	for k, s := range scripts {
		if k != "payments/reconciler" && strings.Contains(s, "7f3c91") {
			t.Errorf("%s also holds the answer trace", k)
		}
	}
	testutil.Equal(t, strings.Contains(scripts["shipping/api"], "label write failed trace=91d0aa"), true)
	testutil.Equal(t, strings.Contains(scripts["shipping/exporter"], "ledger write slow trace=2b8e44"), true)
	testutil.Equal(t, strings.Contains(scripts["payments/api"], "write"), false)

	// The question names the Pods but never a container or the answer.
	q := string(p.Files[problem.QuestionFile])
	for _, leak := range []string{"reconciler", "exporter", "cache", "proxy", "7f3c91", "91d0aa", "api"} {
		if strings.Contains(q, leak) {
			t.Errorf("question leaks %q", leak)
		}
	}

	// Solution and criteria.
	testutil.Equal(t, len(p.Setup), 1)
	steps, _ = mock02Steps(t, p, p.Solution)
	testutil.Equal(t, steps, []string{"file answers/hunt.txt <= solution/hunt.txt"})
	testutil.Equal(t, string(p.Files["solution/hunt.txt"]), "pod=payments\ncontainer=reconciler\ntrace=7f3c91\n")
	crit := mock02Criteria(p)
	for id, line := range map[string]string{
		"pod":       `^\s*pod\s*=\s*payments\s*$`,
		"container": `^\s*container\s*=\s*reconciler\s*$`,
		"trace":     `^\s*trace\s*=\s*7f3c91\s*$`,
	} {
		testutil.Equal(t, crit[id].Kind, model.CriterionFile)
		sameJSON(t, id+" args", crit[id].Args, map[string]any{"path": "answers/hunt.txt", "format": "text", "matches": []any{line}})
	}
	mock02CheckAnswerFiles(t, p, "answers/hunt.txt", p.Solution)

	// Cases: only the answer file changes, each in exactly its named way.
	answers := map[string]string{
		"decoy-pod":                "pod=shipping\ncontainer=reconciler\ntrace=7f3c91\n",
		"default-container":        "pod=payments\ncontainer=api\ntrace=7f3c91\n",
		"wrong-trace":              "pod=payments\ncontainer=reconciler\ntrace=91d0aa\n",
		"pod-only":                 "pod=payments\n",
		"alternative-loose-format": "\n  trace = 7f3c91  \n\ncontainer\t=\treconciler \npod = payments\t\n",
	}
	testutil.Equal(t, len(answers), len(p.Cases))
	for _, c := range p.Cases {
		steps, _ := mock02Steps(t, p, c.Actions)
		testutil.Equal(t, len(steps), 1)
		text, wrote := mock02AnswerText(p, c.Actions, "answers/hunt.txt")
		testutil.Equal(t, wrote, true)
		testutil.Equal(t, text, answers[c.ID])
	}
}

// -------------------------------------------------------- scheduling-fix-001

const (
	schedulingScript   = `echo "report-runner started"; exec sleep 3600`
	schedulingSolution = "FailedScheduling\n0/1 nodes are available: 1 node(s) didn't match Pod's node affinity/selector. preemption: 0/1 nodes are available: 1 Preemption is not helpful for scheduling.\n"
)

func TestMock02SchedulingFixContracts(t *testing.T) {
	p := loadGroup(t, []string{"scheduling-fix-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-scheduling-fix-001-a jk-scheduling-fix-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)
	testutil.Equal(t, p.Scope.Namespaces == nil, true)

	// podSpec reads the facts the criteria grade from a Deployment.
	type facts struct {
		replicas, cpu, memory string
		selector              map[string]any
	}
	read := func(label string, d map[string]any) facts {
		t.Helper()
		testutil.Equal(t, nestedString(t, d, "metadata", "namespace"), ns)
		testutil.Equal(t, nestedString(t, d, "metadata", "name"), "reports")
		sameJSON(t, label+" selector", mock02Specs(t, d, "spec", "selector"), map[string]any{"matchLabels": map[string]any{"app": "reports"}})
		pod := mock02Specs(t, d, "spec", "template", "spec")
		cs := pod["containers"].([]any)
		testutil.Equal(t, len(cs), 1)
		c := cs[0].(map[string]any)
		testutil.Equal(t, c["name"], any("app"))
		testutil.Equal(t, c["image"], any(mock02Image))
		testutil.Equal(t, c["imagePullPolicy"], any("Never"))
		sameJSON(t, label+" command", c["command"], []any{"sh", "-c", schedulingScript})
		if _, ok := c["resources"].(map[string]any)["limits"]; ok {
			t.Errorf("%s sets limits", label)
		}
		req := nestedMap(t, c, "resources", "requests")
		testutil.Equal(t, len(req), 2)
		sel, _ := pod["nodeSelector"].(map[string]any)
		return facts{nestedString(t, d, "spec", "replicas"), fmt.Sprint(req["cpu"]), fmt.Sprint(req["memory"]), sel}
	}
	same := func(a, b string) bool {
		qa, errA := resource.ParseQuantity(a)
		qb, errB := resource.ParseQuantity(b)
		return errA == nil && errB == nil && qa.Cmp(qb) == 0
	}

	// Setup: a Deployment whose Pods can never be scheduled. The selector is
	// the first filter that fails; the requests fit no node.
	steps, setup := mock02Steps(t, p, p.Setup)
	testutil.Equal(t, steps, []string{"apply Deployment/reports"})
	bad := read("setup", setup["Deployment/reports"])
	testutil.Equal(t, bad.replicas, "2")
	sameJSON(t, "setup nodeSelector", bad.selector, map[string]any{"kubernetes.io/os": "windows"})
	testutil.Equal(t, same(bad.cpu, "64"), true)
	testutil.Equal(t, same(bad.memory, "256Gi"), true)

	// Solution: the corrected Deployment, then the answer file.
	steps, sol := mock02Steps(t, p, p.Solution)
	testutil.Equal(t, steps, []string{"apply Deployment/reports", "file answers/scheduling.txt <= solution/scheduling.txt"})
	good := read("solution", sol["Deployment/reports"])
	testutil.Equal(t, good.replicas, "2")
	sameJSON(t, "solution nodeSelector", good.selector, map[string]any{"kubernetes.io/os": "linux"})
	testutil.Equal(t, same(good.cpu, "100m"), true)
	testutil.Equal(t, same(good.memory, "64Mi"), true)
	testutil.Equal(t, string(p.Files["solution/scheduling.txt"]), schedulingSolution)

	// Criteria.
	crit := mock02Criteria(p)
	ref := model.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "${namespace}", Name: "reports"}
	const cpath = "spec.template.spec.containers[name=app]"
	for id, field := range map[string]map[string]any{
		"node-selector":  {"path": "spec.template.spec.nodeSelector['kubernetes.io/os']", "equals": "linux"},
		"cpu-request":    {"path": cpath + ".resources.requests.cpu", "equals": "100m"},
		"memory-request": {"path": cpath + ".resources.requests.memory", "equals": "64Mi"},
	} {
		testutil.Equal(t, crit[id].Kind, model.CriterionField)
		testutil.Equal(t, crit[id].Target, ref)
		testutil.Equal(t, crit[id].DependsOn == nil, true)
		sameJSON(t, id+" args", crit[id].Args, map[string]any{"fields": []any{field}})
	}
	// A Pod blocked by a wrong selector or requests is the learner's fault,
	// but only these field criteria prove it without ever showing "Insufficient
	// ..." (an environment ERROR) to ready: ready sits behind all three.
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	testutil.Equal(t, crit["ready"].Target, ref)
	sameJSON(t, "ready args", crit["ready"].Args, map[string]any{"replicas": 2})
	testutil.Equal(t, crit["ready"].DependsOn, []string{"node-selector", "cpu-request", "memory-request"})
	testutil.Equal(t, crit["ready"].Timeout, 90*time.Second)
	testutil.Equal(t, crit["started"].Kind, model.CriterionLogs)
	testutil.Equal(t, crit["started"].Target, ref)
	sameJSON(t, "started args", crit["started"].Args, map[string]any{"container": "app", "pods": "all", "matches": []any{"(?m)^report-runner started$"}, "wait": true})
	testutil.Equal(t, crit["started"].DependsOn, []string{"ready"})
	testutil.Equal(t, crit["started"].Timeout, 30*time.Second)
	sameJSON(t, "event-reason args", crit["event-reason"].Args, map[string]any{"path": "answers/scheduling.txt", "format": "text", "matches": []any{`^\s*FailedScheduling\s*$`}})
	sameJSON(t, "event-cause args", crit["event-cause"].Args, map[string]any{"path": "answers/scheduling.txt", "format": "text", "matches": []any{`(?i)(affinity/selector|node selector|nodeselector)`}})
	mock02CheckAnswerFiles(t, p, "answers/scheduling.txt", p.Solution)
	// The later "Insufficient" reason is not the first one and earns nothing.
	insufficient := "FailedScheduling\n0/1 nodes are available: 1 Insufficient cpu, 1 Insufficient memory.\n"
	testutil.Equal(t, mock02FileVerdict(t, crit["event-cause"], insufficient, true), model.StatusFail)
	testutil.Equal(t, mock02FileVerdict(t, crit["event-reason"], insufficient, true), model.StatusPass)

	// Cases. Each applies the solution Deployment with exactly one mistake
	// (alternatives: an equivalent form) and the solution answer file, except
	// where the case names the answer file as the mistake. Expected statuses
	// follow from the Deployment facts and the answer text.
	type deployCase struct {
		steps  []string
		answer string // "" = solution text, "none" = no file, else the text
		mutate func(map[string]any)
	}
	podSpec := func(o map[string]any) map[string]any { return mock02Specs(t, o, "spec", "template", "spec") }
	setReq := func(o map[string]any, cpu, mem any) {
		r := nestedMap(t, mock02Container0(t, o), "resources", "requests")
		r["cpu"], r["memory"] = cpu, mem
	}
	apply, file := "apply Deployment/reports", "file answers/scheduling.txt <= solution/scheduling.txt"
	cases := map[string]deployCase{
		"selector-only":    {[]string{apply, file}, "", func(o map[string]any) { setReq(o, "64", "256Gi") }},
		"requests-only":    {[]string{apply, file}, "", func(o map[string]any) { podSpec(o)["nodeSelector"] = map[string]any{"kubernetes.io/os": "windows"} }},
		"memory-too-large": {[]string{apply, file}, "", func(o map[string]any) { setReq(o, "100m", "256Gi") }},
		"selector-removed": {[]string{"delete Deployment/reports", apply, file}, "", func(o map[string]any) { delete(podSpec(o), "nodeSelector") }},
		"wrong-reason":     {[]string{apply, "file answers/scheduling.txt <= cases/reason-insufficient.txt"}, insufficient, func(map[string]any) {}},
		"no-answer-file":   {[]string{apply}, "none", func(map[string]any) {}},
		"alternative-recreated": {[]string{"delete Deployment/reports", apply, file}, "", func(o map[string]any) {
			podSpec(o)["terminationGracePeriodSeconds"] = 0
			meta := nestedMap(t, o, "spec", "template", "metadata", "labels")
			meta["tier"] = "batch"
		}},
		"alternative-equivalent-values": {[]string{apply, "file answers/scheduling.txt <= cases/reason-loose.txt"}, "\n  FailedScheduling  \n\n  0/1 nodes are available: 1 node(s) didn't match Pod's node selector.\t\n", func(o map[string]any) { setReq(o, "0.1", "65536Ki") }},
	}
	testutil.Equal(t, len(cases), len(p.Cases))
	for _, c := range p.Cases {
		dc, ok := cases[c.ID]
		if !ok {
			t.Fatalf("no contract for case %s", c.ID)
		}
		got, objs := mock02Steps(t, p, c.Actions)
		testutil.Equal(t, got, dc.steps)
		want := mock02Clone(t, sol["Deployment/reports"])
		dc.mutate(want)
		sameJSON(t, c.ID+" Deployment", objs["Deployment/reports"], want)
		text, wrote := mock02AnswerText(p, c.Actions, "answers/scheduling.txt")
		switch dc.answer {
		case "":
			testutil.Equal(t, text, schedulingSolution)
		case "none":
			testutil.Equal(t, wrote, false)
		default:
			testutil.Equal(t, text, dc.answer)
		}

		// The Deployment criteria of this case, derived from its facts.
		d := read(c.ID, objs["Deployment/reports"])
		pass := map[string]bool{
			"node-selector":  d.selector["kubernetes.io/os"] == "linux",
			"cpu-request":    same(d.cpu, "100m"),
			"memory-request": same(d.memory, "64Mi"),
		}
		pass["ready"] = pass["node-selector"] && pass["cpu-request"] && pass["memory-request"]
		pass["started"] = pass["ready"]
		for id, ok := range pass {
			status := model.StatusFail
			if ok {
				status = model.StatusPass
			}
			if c.Expected[id] != status {
				t.Errorf("case %s criterion %s: the Deployment earns %s, expected %s", c.ID, id, status, c.Expected[id])
			}
		}
	}
}

// ------------------------------------------------------------------ coverage

// TestMock02ContentCoverage pins the design-build-2, deployment-2
// and observability-2 groups of curriculum/coverage.yaml.
func TestMock02ContentCoverage(t *testing.T) {
	want := map[string]struct {
		domain   string
		points   int
		problems []string
	}{
		"design-build-2":  {model.DomainDesignBuild, 16, mock02DesignBuildIDs},
		"deployment-2":    {model.DomainDeployment, 15, mock02DeploymentIDs},
		"observability-2": {model.DomainObservability, 10, mock02ObservabilityIDs},
	}
	found := map[string]int{}
	for _, g := range readCoverageGroups(t) {
		w, ok := want[g.ID]
		if !ok {
			continue
		}
		found[g.ID]++
		testutil.Equal(t, g.Domain, w.domain)
		testutil.Equal(t, g.Count, len(w.problems))
		testutil.Equal(t, g.Points, w.points)
		testutil.Equal(t, g.Problems, w.problems)
	}
	testutil.Equal(t, found, map[string]int{"design-build-2": 1, "deployment-2": 1, "observability-2": 1})
}

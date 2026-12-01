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
//	Task 5 (environment-security): sa-token-001, config-volume-001, fsgroup-001, pod-log-rbac-001
//	Task 6 (networking): headless-001, egress-policy-001

// mock02IDs lists every mock-02 problem written so far, in task order.
var mock02IDs = []string{"job-parallel-001", "command-args-001", "native-sidecar-001", "helm-rollback-001", "recreate-strategy-001", "logs-hunt-001", "scheduling-fix-001", "sa-token-001", "config-volume-001", "fsgroup-001", "pod-log-rbac-001", "headless-001", "egress-policy-001"}

// mock02DesignBuildIDs is the design-build-2 coverage group.
var mock02DesignBuildIDs = []string{"job-parallel-001", "command-args-001", "native-sidecar-001"}

// mock02DeploymentIDs is the deployment-2 coverage group.
var mock02DeploymentIDs = []string{"helm-rollback-001", "recreate-strategy-001"}

// mock02ObservabilityIDs is the observability-2 coverage group.
var mock02ObservabilityIDs = []string{"logs-hunt-001", "scheduling-fix-001"}

// mock02SecurityIDs is the environment-security-2 coverage group.
var mock02SecurityIDs = []string{"sa-token-001", "config-volume-001", "fsgroup-001", "pod-log-rbac-001"}

// mock02NetworkingIDs is the networking-2 coverage group.
var mock02NetworkingIDs = []string{"headless-001", "egress-policy-001"}

const (
	mock02DesignBuildCompetency = "Design and build workloads with observable application behavior"
	mock02DeploymentCompetency  = "Deploy applications with observable release and rollout goals"
	mock02LogsCompetency        = "Search container logs to locate a failing component"
	mock02SchedulingCompetency  = "Diagnose Pending Pods from events and scheduling constraints"
)

// mock02Competencies pins each package's competency list.
var mock02Competencies = map[string][]string{
	"job-parallel-001":      {mock02DesignBuildCompetency},
	"command-args-001":      {mock02DesignBuildCompetency},
	"native-sidecar-001":    {mock02DesignBuildCompetency},
	"helm-rollback-001":     {mock02DeploymentCompetency},
	"recreate-strategy-001": {mock02DeploymentCompetency},
	"logs-hunt-001":         {mock02LogsCompetency},
	"scheduling-fix-001":    {mock02SchedulingCompetency},
	"sa-token-001":          {"ServiceAccount"},
	"config-volume-001":     {"ConfigMap", "Secret"},
	"fsgroup-001":           {"SecurityContext and capabilities"},
	"pod-log-rbac-001":      {"authentication and authorization", "ServiceAccount"},
	"headless-001":          {"Service access and troubleshooting"},
	"egress-policy-001":     {"NetworkPolicy"},
}

var mock02Domains = map[string]string{
	"job-parallel-001":      model.DomainDesignBuild,
	"command-args-001":      model.DomainDesignBuild,
	"native-sidecar-001":    model.DomainDesignBuild,
	"helm-rollback-001":     model.DomainDeployment,
	"recreate-strategy-001": model.DomainDeployment,
	"logs-hunt-001":         model.DomainObservability,
	"scheduling-fix-001":    model.DomainObservability,
	"sa-token-001":          model.DomainEnvironmentSecurity,
	"config-volume-001":     model.DomainEnvironmentSecurity,
	"fsgroup-001":           model.DomainEnvironmentSecurity,
	"pod-log-rbac-001":      model.DomainEnvironmentSecurity,
	"headless-001":          model.DomainNetworking,
	"egress-policy-001":     model.DomainNetworking,
}

var mock02Types = map[string]string{
	"job-parallel-001":      "build",
	"command-args-001":      "modify",
	"native-sidecar-001":    "build",
	"helm-rollback-001":     "troubleshoot",
	"recreate-strategy-001": "modify",
	"logs-hunt-001":         "troubleshoot",
	"scheduling-fix-001":    "troubleshoot",
	"sa-token-001":          "build",
	"config-volume-001":     "build",
	"fsgroup-001":           "behavioral",
	"pod-log-rbac-001":      "modify",
	"headless-001":          "build",
	"egress-policy-001":     "behavioral",
}

var mock02Difficulties = map[string]string{
	"job-parallel-001":      "easy",
	"command-args-001":      "easy",
	"native-sidecar-001":    "hard",
	"helm-rollback-001":     "medium",
	"recreate-strategy-001": "medium",
	"logs-hunt-001":         "easy",
	"scheduling-fix-001":    "medium",
	"sa-token-001":          "easy",
	"config-volume-001":     "medium",
	"fsgroup-001":           "hard",
	"pod-log-rbac-001":      "hard",
	"headless-001":          "easy",
	"egress-policy-001":     "hard",
}

var mock02Points = map[string]int{
	"job-parallel-001":      4,
	"command-args-001":      5,
	"native-sidecar-001":    7,
	"helm-rollback-001":     7,
	"recreate-strategy-001": 8,
	"logs-hunt-001":         3,
	"scheduling-fix-001":    7,
	"sa-token-001":          4,
	"config-volume-001":     6,
	"fsgroup-001":           7,
	"pod-log-rbac-001":      8,
	"headless-001":          6,
	"egress-policy-001":     8,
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
	"sa-token-001":          0,
	"config-volume-001":     1,
	"fsgroup-001":           1,
	"pod-log-rbac-001":      4,
	"headless-001":          1,
	// Prediction, not certified: with no policy every denied source connects.
	"egress-policy-001": 4,
}

var mock02Capabilities = map[string][]string{
	"job-parallel-001":      nil,
	"command-args-001":      nil,
	"native-sidecar-001":    nil,
	"helm-rollback-001":     nil,
	"recreate-strategy-001": nil,
	"logs-hunt-001":         nil,
	"scheduling-fix-001":    nil,
	"sa-token-001":          nil,
	"config-volume-001":     nil,
	"fsgroup-001":           nil,
	"pod-log-rbac-001":      nil,
	"headless-001":          nil,
	"egress-policy-001":     {"network-policy"},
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
	"sa-token-001": {
		"automount-default":        2,
		"pod-override":             3,
		"default-account":          2,
		"pod-level-opt-out":        3,
		"alternative-both-opt-out": 4,
	},
	"config-volume-001": {
		"all-keys-mounted":            2,
		"default-secret-mode":         5,
		"wrong-mount-path":            5,
		"secret-value-as-name":        2,
		"secret-recreated":            5,
		"alternative-item-mode":       6,
		"alternative-readonly-mounts": 6,
	},
	"fsgroup-001": {
		"root-with-fsgroup":           2,
		"no-fsgroup":                  5,
		"no-run-as-group":             5,
		"wrong-fsgroup":               5,
		"supplemental-instead":        6,
		"alternative-container-level": 7,
	},
	"pod-log-rbac-001": {
		"logs-added-only":         5,
		"exec-added":              7,
		"cluster-binding-kept":    6,
		"bound-to-default":        5,
		"all-resources":           6,
		"alternative-split-roles": 8,
	},
	"headless-001": {
		"cluster-ip":                    4,
		"wrong-selector":                3,
		"extra-selector-label":          3,
		"other-name":                    1,
		"wrong-port":                    4,
		"alternative-named-target-port": 6,
	},
	// Predictions for an enforcing host: not certified (the sandbox does not
	// enforce NetworkPolicy). TestMock02EgressPolicyContracts derives every
	// vector below from the policies of the case with an offline evaluator.
	"egress-policy-001": {
		"deny-all":                      2,
		"dns-only":                      2,
		"any-db-port":                   7,
		"anywhere-8080":                 5,
		"db-any-namespace":              7,
		"app-only":                      7,
		"allow-app-only":                6,
		"alternative-single-policy":     8,
		"alternative-match-expressions": 8,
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
	"sa-token-001":          {"service-account", "pod-account", "ready", "no-token"},
	"config-volume-001":     {"config-volume", "secret-volume", "ready", "config-output", "secret-mode", "secret-unchanged"},
	"fsgroup-001":           {"ready", "run-as-user", "run-as-group", "fs-group", "process-uid", "process-gid", "volume-write"},
	"pod-log-rbac-001":      {"get-pods", "get-logs", "no-list-watch", "no-delete", "no-exec", "one-namespace", "nothing-else", "default-sa"},
	"headless-001":          {"web-ready", "headless", "selector", "port", "service-answers", "pod-dns"},
	"egress-policy-001":     {"db-ready", "cache-ready", "db-reachable", "batch-reachable", "cache-blocked", "admin-blocked", "other-ns-blocked", "batch-cache-blocked"},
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
	"sa-token-001": {
		"ServiceAccount named `metrics-agent`",
		"`automountServiceAccountToken: false`",
		"Pod `agent`",
		"`serviceAccountName`",
		"container named `app`",
		"`token=absent`",
		"10-second stability window, 60-second limit",
		"30-second limit",
		"Each requirement is worth 1 point",
	},
	"config-volume-001": {
		"ConfigMap `site-config`",
		"Secret `site-secret`",
		"Pod `site`",
		"container named `web`",
		"volume named `config`",
		"`/etc/site`",
		"`items`",
		"`greeting.txt`",
		"`motd.txt`",
		"volume named `creds`",
		"`/etc/site-secret`",
		"mode `0400`",
		"`defaultMode: 0400`",
		"still hold the `password` value",
		"the grade never shows it",
		"10-second stability window, 60-second limit",
		"`welcome=to the site`",
		"`currency=EUR`",
		"`closed on sundays`",
		"`secret-mode=400`",
		"30-second limit",
		"Each requirement is worth 1 point",
	},
	"fsgroup-001": {
		"Deployment `ledger-writer`",
		"init container `prepare`",
		"volume `data`",
		"`/data`",
		"group `30001`",
		"`refusing to run as root`",
		"`write ok`",
		"`write failed`",
		"user ID `10001` (`runAsUser`)",
		"group ID `20001` (`runAsGroup`)",
		"`fsGroup`",
		"10-second stability window, 90-second limit",
		"`id -u`",
		"`id -g`",
		"30-second limit",
		"Each requirement is worth 1 point",
	},
	"pod-log-rbac-001": {
		"ServiceAccount `log-viewer`",
		"Role `pod-access`",
		"ClusterRoleBinding",
		"`get` on `pods`",
		"`get` on `pods/log`",
		"`list` and `watch` on `pods`",
		"`delete` and `deletecollection` on `pods`",
		"`create` and `get` on `pods/exec`",
		"`kube-system`",
		"across all namespaces",
		"`secrets`, `configmaps` and `services`",
		"`default` ServiceAccount",
		"not removed when the problem is reset",
		"Each requirement is worth 1 point",
	},
	"headless-001": {
		"StatefulSet `web`",
		"Deployment `reader`",
		"`reader: web-0 answered hello from web-0`",
		"`reader: web-0 unreachable`",
		"headless Service named `web`",
		"`clusterIP: None`",
		"exactly the label `app: web`",
		"port name `http`",
		"port `8080`",
		"`hello from web-`",
		"10-second stability window, 90-second limit",
		"60-second limit",
		"keeps requesting by itself",
		"Each requirement is worth 1 point",
	},
	"egress-policy-001": {
		"Deployments `db`, `cache` and `client`",
		"`role: db`",
		"`role: cache`",
		"`db-ok`",
		"`db-admin-ok`",
		"`cache-ok`",
		"`${namespace}-ext`",
		"`ext-db-ok`",
		"NetworkPolicies in `${namespace}` only",
		"every Pod in `${namespace}`",
		"keeps DNS working",
		"TCP port `8080`",
		"Blocked means that the connection times out while an allowed client reaches the same Pod",
		"`role: app`",
		"`role: batch`",
		"`role: control`",
		"10-second stability window, 90-second limit",
		"60-second limit",
		"this point needs",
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
// TestMock02BankPreflight runs the static half of validation (criterion
// arguments against the real checkers) for every mock-02 package.
func TestMock02BankPreflight(t *testing.T) { preflightBank(t, mock02Load(t)) }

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
			testutil.Equal(t, p.Competencies, mock02Competencies[p.ID])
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

// ------------------------------------------------------------ sa-token-001

const saTokenScript = `if [ -e /var/run/secrets/kubernetes.io/serviceaccount/token ]; then echo token=mounted; else echo token=absent; fi; exec sleep 3600`

func TestMock02SaTokenContracts(t *testing.T) {
	p := loadGroup(t, []string{"sa-token-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-sa-token-001-a jk-sa-token-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"ConfigMap/task-notes"})

	// Solution: the ServiceAccount that opts out of the token mount, then the
	// Pod that runs as it and says nothing about mounting itself.
	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"ServiceAccount/metrics-agent", "Pod/agent"})
	sa, pod := sol.objs["ServiceAccount/metrics-agent"], sol.objs["Pod/agent"]
	testutil.Equal(t, nestedString(t, sa, "metadata", "namespace"), ns)
	testutil.Equal(t, sa["automountServiceAccountToken"], any(false))
	testutil.Equal(t, nestedString(t, pod, "metadata", "namespace"), ns)
	spec := mock02Specs(t, pod, "spec")
	testutil.Equal(t, spec["serviceAccountName"], any("metrics-agent"))
	if _, ok := spec["automountServiceAccountToken"]; ok {
		t.Error("the solution Pod sets automountServiceAccountToken itself")
	}
	app := mock02PodContainer(t, pod, false, "app")
	testutil.Equal(t, len(spec["containers"].([]any)), 1)
	testutil.Equal(t, app["image"], any(mock02Image))
	testutil.Equal(t, app["imagePullPolicy"], any("Never"))
	sameJSON(t, "app command", app["command"], []any{"sh", "-c", saTokenScript})

	crit := mock02Criteria(p)
	saRef := model.ObjectRef{APIVersion: "v1", Kind: "ServiceAccount", Namespace: "${namespace}", Name: "metrics-agent"}
	podRef := model.ObjectRef{APIVersion: "v1", Kind: "Pod", Namespace: "${namespace}", Name: "agent"}
	testutil.Equal(t, crit["service-account"].Kind, model.CriterionField)
	testutil.Equal(t, crit["service-account"].Target, saRef)
	sameJSON(t, "service-account args", crit["service-account"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "automountServiceAccountToken", "equals": false},
	}})
	testutil.Equal(t, crit["pod-account"].Kind, model.CriterionField)
	testutil.Equal(t, crit["pod-account"].Target, podRef)
	sameJSON(t, "pod-account args", crit["pod-account"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "spec.serviceAccountName", "equals": "metrics-agent"},
	}})
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	testutil.Equal(t, crit["ready"].Target, podRef)
	testutil.Equal(t, crit["ready"].Timeout, 60*time.Second)
	testutil.Equal(t, crit["no-token"].Kind, model.CriterionLogs)
	testutil.Equal(t, crit["no-token"].Target, podRef)
	sameJSON(t, "no-token args", crit["no-token"].Args, map[string]any{"container": "app", "matches": []any{"(?m)^token=absent$"}, "wait": true})
	testutil.Equal(t, crit["no-token"].DependsOn, []string{"ready"})
	testutil.Equal(t, crit["no-token"].Timeout, 30*time.Second)

	// Cases: the solution with exactly one named mistake.
	mutations := map[string]func(sa, pod map[string]any){
		"automount-default": func(sa, pod map[string]any) { delete(sa, "automountServiceAccountToken") },
		"pod-override":      func(sa, pod map[string]any) { mock02Specs(t, pod, "spec")["automountServiceAccountToken"] = true },
		"default-account":   func(sa, pod map[string]any) { delete(mock02Specs(t, pod, "spec"), "serviceAccountName") },
		"pod-level-opt-out": func(sa, pod map[string]any) {
			delete(mock02Specs(t, pod, "spec"), "serviceAccountName")
			mock02Specs(t, pod, "spec")["automountServiceAccountToken"] = false
		},
		"alternative-both-opt-out": func(sa, pod map[string]any) { mock02Specs(t, pod, "spec")["automountServiceAccountToken"] = false },
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for _, c := range p.Cases {
		mutate, ok := mutations[c.ID]
		if !ok {
			t.Fatalf("no contract for case %s", c.ID)
		}
		g := mock02Group(t, p, c.ID, c.Actions)
		testutil.Equal(t, g.order, []string{"ServiceAccount/metrics-agent", "Pod/agent"})
		testutil.Equal(t, len(g.deleted), 0)
		wantSA, wantPod := mock02Clone(t, sa), mock02Clone(t, pod)
		mutate(wantSA, wantPod)
		sameJSON(t, c.ID+" ServiceAccount", g.objs["ServiceAccount/metrics-agent"], wantSA)
		sameJSON(t, c.ID+" Pod", g.objs["Pod/agent"], wantPod)

		// The criteria this case earns, derived from its facts: the token is
		// mounted unless the Pod, or else its ServiceAccount, opts out.
		gotSA, gotPod := g.objs["ServiceAccount/metrics-agent"], g.objs["Pod/agent"]
		podSpec := mock02Specs(t, gotPod, "spec")
		account, _ := podSpec["serviceAccountName"].(string)
		mounted := true
		if v, ok := podSpec["automountServiceAccountToken"].(bool); ok {
			mounted = v
		} else if account == "metrics-agent" {
			if v, ok := gotSA["automountServiceAccountToken"].(bool); ok {
				mounted = v
			}
		}
		saOff, _ := gotSA["automountServiceAccountToken"].(bool)
		pass := map[string]bool{
			"service-account": gotSA["automountServiceAccountToken"] == any(false) && !saOff,
			"pod-account":     account == "metrics-agent",
			"ready":           true,
			"no-token":        !mounted,
		}
		for id, ok := range pass {
			status := model.StatusFail
			if ok {
				status = model.StatusPass
			}
			if c.Expected[id] != status {
				t.Errorf("case %s criterion %s: the objects earn %s, expected %s", c.ID, id, status, c.Expected[id])
			}
		}
	}
}

// -------------------------------------------------------- config-volume-001

const (
	configVolumeCanary = "jk-canary-b41e9c07"
	configVolumeScript = `cat /etc/site/greeting.txt; cat /etc/site/motd.txt; printf 'secret-mode=%s\n' "$(stat -L -c %a /etc/site-secret/password)"; exec sleep 3600`
)

// mock02Forbidden lists, per problem, strings that no evaluation may ever
// contain: the Secret values the packages plant. TestMock02Bank hands them to
// the leak guard of bankProgress (ruling P4).
var mock02Forbidden = map[string][]string{
	"config-volume-001": {configVolumeCanary},
}

func mock02Volume(t *testing.T, pod map[string]any, name string) map[string]any {
	t.Helper()
	for _, v := range mock02Specs(t, pod, "spec")["volumes"].([]any) {
		if m := v.(map[string]any); m["name"] == name {
			return m
		}
	}
	t.Fatalf("pod has no volume %q", name)
	return nil
}

func mock02Mount(t *testing.T, pod map[string]any, name string) map[string]any {
	t.Helper()
	c := mock02PodContainer(t, pod, false, "web")
	for _, m := range c["volumeMounts"].([]any) {
		if mm := m.(map[string]any); mm["name"] == name {
			return mm
		}
	}
	t.Fatalf("container web has no mount %q", name)
	return nil
}

func TestMock02ConfigVolumeContracts(t *testing.T) {
	p := loadGroup(t, []string{"config-volume-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-config-volume-001-a jk-config-volume-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	// Setup: the ConfigMap with three keys and the Secret with the canary.
	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"ConfigMap/site-config", "Secret/site-secret"})
	cm := setup.objs["ConfigMap/site-config"]
	testutil.Equal(t, nestedString(t, cm, "metadata", "namespace"), ns)
	sameJSON(t, "ConfigMap data", cm["data"], map[string]any{
		"greeting": "welcome=to the site\ncurrency=EUR\n",
		"motd":     "closed on sundays\n",
		"internal": "not-for-the-pod\n",
	})
	sec := setup.objs["Secret/site-secret"]
	testutil.Equal(t, nestedString(t, sec, "metadata", "namespace"), ns)
	testutil.Equal(t, nestedString(t, sec, "stringData", "password"), configVolumeCanary)
	testutil.Equal(t, len(nestedMap(t, sec, "stringData")), 1)

	// The canary lives in the setup Secret, the secret-unchanged criterion and
	// the one case that plants it as a name: no learner-visible file,
	// feedback or script shows it.
	for name, b := range p.Files {
		if strings.Contains(string(b), configVolumeCanary) && name != "setup/site.yaml" && name != "problem.yaml" && name != "cases/secret-value-as-name.yaml" {
			t.Errorf("%s contains the planted Secret value", name)
		}
	}
	for _, c := range p.Criteria {
		if strings.Contains(c.Feedback, configVolumeCanary) {
			t.Errorf("feedback of %s contains the planted Secret value", c.ID)
		}
	}
	if strings.Contains(configVolumeScript, "cat /etc/site-secret") {
		t.Error("the script prints the Secret")
	}

	// Solution: one Pod with the two volumes.
	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"Pod/site"})
	testutil.Equal(t, len(sol.deleted), 0)
	pod := sol.objs["Pod/site"]
	testutil.Equal(t, nestedString(t, pod, "metadata", "namespace"), ns)
	web := mock02PodContainer(t, pod, false, "web")
	testutil.Equal(t, len(mock02Specs(t, pod, "spec")["containers"].([]any)), 1)
	testutil.Equal(t, web["image"], any(mock02Image))
	testutil.Equal(t, web["imagePullPolicy"], any("Never"))
	sameJSON(t, "web command", web["command"], []any{"sh", "-c", configVolumeScript})
	sameJSON(t, "config volume", mock02Volume(t, pod, "config"), map[string]any{"name": "config", "configMap": map[string]any{
		"name": "site-config",
		"items": []any{
			map[string]any{"key": "greeting", "path": "greeting.txt"},
			map[string]any{"key": "motd", "path": "motd.txt"},
		}}})
	sameJSON(t, "creds volume", mock02Volume(t, pod, "creds"), map[string]any{"name": "creds", "secret": map[string]any{"secretName": "site-secret", "defaultMode": 256}})
	sameJSON(t, "config mount", mock02Mount(t, pod, "config"), map[string]any{"name": "config", "mountPath": "/etc/site"})
	sameJSON(t, "creds mount", mock02Mount(t, pod, "creds"), map[string]any{"name": "creds", "mountPath": "/etc/site-secret"})

	// Criteria.
	crit := mock02Criteria(p)
	podRef := model.ObjectRef{APIVersion: "v1", Kind: "Pod", Namespace: "${namespace}", Name: "site"}
	for _, id := range []string{"config-volume", "secret-volume", "ready", "config-output", "secret-mode"} {
		testutil.Equal(t, crit[id].Target, podRef)
	}
	testutil.Equal(t, crit["config-volume"].Kind, model.CriterionField)
	sameJSON(t, "config-volume args", crit["config-volume"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "spec.volumes[name=config].configMap.name", "equals": "site-config"},
		map[string]any{"path": "spec.volumes[name=config].configMap.items[key=greeting].path", "equals": "greeting.txt"},
		map[string]any{"path": "spec.volumes[name=config].configMap.items[key=motd].path", "equals": "motd.txt"},
		map[string]any{"path": "spec.volumes[name=config].configMap.items[key=internal]", "exists": false},
	}})
	testutil.Equal(t, crit["secret-volume"].Kind, model.CriterionField)
	sameJSON(t, "secret-volume args", crit["secret-volume"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "spec.volumes[name=creds].secret.secretName", "equals": "site-secret"},
	}})
	// A Pod whose volume cannot be mounted stays in ContainerCreating, which
	// ready cannot attribute to the learner (ERROR), so ready waits for both.
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	testutil.Equal(t, crit["ready"].DependsOn, []string{"config-volume", "secret-volume"})
	testutil.Equal(t, crit["ready"].Timeout, 60*time.Second)
	testutil.Equal(t, crit["config-output"].Kind, model.CriterionLogs)
	sameJSON(t, "config-output args", crit["config-output"].Args, map[string]any{
		"container": "web", "wait": true,
		"matches":      []any{"(?m)^welcome=to the site$", "(?m)^currency=EUR$", "(?m)^closed on sundays$"},
		"not_contains": []any{"not-for-the-pod"},
	})
	testutil.Equal(t, crit["secret-mode"].Kind, model.CriterionLogs)
	sameJSON(t, "secret-mode args", crit["secret-mode"].Args, map[string]any{"container": "web", "wait": true, "matches": []any{"(?m)^secret-mode=400$"}})
	for _, id := range []string{"config-output", "secret-mode"} {
		testutil.Equal(t, crit[id].DependsOn, []string{"ready"})
		testutil.Equal(t, crit[id].Timeout, 30*time.Second)
	}
	// secret-unchanged reads the Secret without any prerequisite, so the
	// redactor learns the value whatever else fails.
	testutil.Equal(t, crit["secret-unchanged"].Kind, model.CriterionField)
	testutil.Equal(t, crit["secret-unchanged"].Target, model.ObjectRef{APIVersion: "v1", Kind: "Secret", Namespace: "${namespace}", Name: "site-secret"})
	testutil.Equal(t, crit["secret-unchanged"].DependsOn == nil, true)
	sameJSON(t, "secret-unchanged args", crit["secret-unchanged"].Args, map[string]any{"fields": []any{
		map[string]any{"path": "data['password']", "equals": configVolumeCanary},
	}})
	testutil.Equal(t, p.InitialExpected["secret-unchanged"], model.StatusPass)

	// Cases: the solution Pod with exactly one named mistake.
	creds := func(o map[string]any) map[string]any { return mock02Volume(t, o, "creds")["secret"].(map[string]any) }
	mutations := map[string]func(map[string]any){
		"all-keys-mounted": func(o map[string]any) {
			delete(mock02Volume(t, o, "config")["configMap"].(map[string]any), "items")
		},
		"default-secret-mode":  func(o map[string]any) { delete(creds(o), "defaultMode") },
		"wrong-mount-path":     func(o map[string]any) { mock02Mount(t, o, "config")["mountPath"] = "/etc/siteconf" },
		"secret-value-as-name": func(o map[string]any) { creds(o)["secretName"] = configVolumeCanary },
		"secret-recreated":     func(o map[string]any) {},
		"alternative-item-mode": func(o map[string]any) {
			delete(creds(o), "defaultMode")
			creds(o)["items"] = []any{map[string]any{"key": "password", "path": "password", "mode": 256}}
		},
		"alternative-readonly-mounts": func(o map[string]any) {
			mock02Mount(t, o, "config")["readOnly"] = true
			mock02Mount(t, o, "creds")["readOnly"] = true
		},
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for _, c := range p.Cases {
		mutate, ok := mutations[c.ID]
		if !ok {
			t.Fatalf("no contract for case %s", c.ID)
		}
		g := mock02Group(t, p, c.ID, c.Actions)
		secretValue := configVolumeCanary
		if c.ID == "secret-recreated" {
			testutil.Equal(t, g.order, []string{"Secret/site-secret", "Pod/site"})
			testutil.Equal(t, g.deleted, []string{"Secret/site-secret"})
			secretValue = nestedString(t, g.objs["Secret/site-secret"], "stringData", "password")
			if secretValue == configVolumeCanary || secretValue == "" {
				t.Errorf("case %s must replace the Secret value, has %q", c.ID, secretValue)
			}
		} else {
			testutil.Equal(t, g.order, []string{"Pod/site"})
			testutil.Equal(t, len(g.deleted), 0)
		}
		want := mock02Clone(t, pod)
		mutate(want)
		got := g.objs["Pod/site"]
		sameJSON(t, c.ID, got, want)

		// The criteria this case earns, derived from the Pod's facts.
		cfg := mock02Volume(t, got, "config")["configMap"].(map[string]any)
		items := map[string]string{}
		cfgItems, _ := cfg["items"].([]any)
		for _, it := range cfgItems {
			m := it.(map[string]any)
			items[fmt.Sprint(m["key"])] = fmt.Sprint(m["path"])
		}
		sec := creds(got)
		configOK := cfg["name"] == "site-config" && items["greeting"] == "greeting.txt" && items["motd"] == "motd.txt" && items["internal"] == ""
		secretOK := sec["secretName"] == "site-secret"
		ready := configOK && secretOK
		mode := 420 // the API default 0644
		if dm, ok := sec["defaultMode"]; ok {
			mode = int(dm.(float64))
		}
		if its, ok := sec["items"].([]any); ok {
			for _, it := range its {
				if m := it.(map[string]any); m["key"] == "password" && m["path"] == "password" {
					if v, ok := m["mode"]; ok {
						mode = int(v.(float64))
					}
				}
			}
		}
		pass := map[string]bool{
			"config-volume":    configOK,
			"secret-volume":    secretOK,
			"ready":            ready,
			"config-output":    ready && mock02Mount(t, got, "config")["mountPath"] == "/etc/site",
			"secret-mode":      ready && mock02Mount(t, got, "creds")["mountPath"] == "/etc/site-secret" && mode == 256,
			"secret-unchanged": secretValue == configVolumeCanary,
		}
		for id, ok := range pass {
			status := model.StatusFail
			if ok {
				status = model.StatusPass
			}
			if c.Expected[id] != status {
				t.Errorf("case %s criterion %s: the Pod earns %s, expected %s", c.ID, id, status, c.Expected[id])
			}
		}
	}
}

// TestMock02LeakGuard proves the leak guard sees the planted Secret value in
// every rendering, names a finding without the value, and is wired to
// config-volume-001.
func TestMock02LeakGuard(t *testing.T) {
	forbidden := mock02Forbidden["config-volume-001"]
	testutil.Equal(t, forbidden, []string{configVolumeCanary})
	score := 1
	eval := func(res model.CheckResult) model.Evaluation {
		return model.Evaluation{Results: []model.CheckResult{{CriterionID: "other", Status: model.StatusPass, Points: 1}, res}, Score: &score, MaxScore: 2, Complete: true}
	}
	clean := eval(model.CheckResult{CriterionID: "secret-volume", Status: model.StatusFail, Reason: "spec.volumes[name=creds].secret.secretName: got [REDACTED], want site-secret",
		Evidence: model.Evidence{Expected: map[string]any{"p": "site-secret"}, Actual: map[string]any{"p": "[REDACTED]"}}})
	if got := evaluationLeaks(clean, forbidden); len(got) != 0 {
		t.Errorf("a redacted evaluation was reported as leaking: %v", got)
	}
	cases := map[string]model.CheckResult{
		"reason":        {CriterionID: "x", Status: model.StatusFail, Reason: "secretName " + configVolumeCanary + " differs"},
		"nested actual": {CriterionID: "x", Status: model.StatusFail, Evidence: model.Evidence{Actual: map[string]any{"volumes": []any{map[string]any{"secretName": configVolumeCanary}}}}},
		"base64 form":   {CriterionID: "x", Status: model.StatusFail, Reason: "data " + base64.StdEncoding.EncodeToString([]byte(configVolumeCanary))},
	}
	for name, res := range cases {
		got := evaluationLeaks(eval(res), forbidden)
		if len(got) == 0 {
			t.Errorf("%s: the canary was not detected", name)
		}
		for _, finding := range got {
			if strings.Contains(finding, configVolumeCanary) {
				t.Errorf("%s: a finding echoes the forbidden value: %q", name, finding)
			}
		}
	}
}

// ------------------------------------------------------------- fsgroup-001

const fsGroupScript = `while true; do if [ "$(id -u)" = 0 ]; then echo "refusing to run as root"; elif { date > /data/heartbeat; } 2>/dev/null; then echo "write ok"; else echo "write failed"; fi; sleep 3; done`

func mock02PodSpec(t *testing.T, deploy map[string]any) map[string]any {
	t.Helper()
	return mock02Specs(t, deploy, "spec", "template", "spec")
}

func TestMock02FsGroupContracts(t *testing.T) {
	p := loadGroup(t, []string{"fsgroup-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-fsgroup-001-a jk-fsgroup-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	// Setup: a Deployment with no securityContext at all. The init container
	// runs as root and makes /data group-writable for group 30001 only.
	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"Deployment/ledger-writer"})
	old := setup.objs["Deployment/ledger-writer"]
	testutil.Equal(t, nestedString(t, old, "metadata", "namespace"), ns)
	testutil.Equal(t, nestedString(t, old, "spec", "replicas"), "1")
	oldSpec := mock02PodSpec(t, old)
	if _, ok := oldSpec["securityContext"]; ok {
		t.Error("the setup Pod already has a Pod securityContext")
	}
	testutil.Equal(t, fmt.Sprint(oldSpec["terminationGracePeriodSeconds"]), "2")
	app := mock02PodContainer(t, map[string]any{"spec": oldSpec}, false, "app")
	prepare := mock02PodContainer(t, map[string]any{"spec": oldSpec}, true, "prepare")
	for _, c := range []map[string]any{app, prepare} {
		testutil.Equal(t, c["image"], any(mock02Image))
		testutil.Equal(t, c["imagePullPolicy"], any("Never"))
		sameJSON(t, "mounts", c["volumeMounts"], []any{map[string]any{"name": "data", "mountPath": "/data"}})
	}
	if _, ok := app["securityContext"]; ok {
		t.Error("the setup app container already has a securityContext")
	}
	sameJSON(t, "app command", app["command"], []any{"sh", "-c", fsGroupScript})
	sameJSON(t, "prepare command", prepare["command"], []any{"sh", "-c", "chgrp 30001 /data && chmod 2770 /data"})
	sameJSON(t, "prepare securityContext", prepare["securityContext"], map[string]any{"runAsUser": 0, "runAsGroup": 0, "runAsNonRoot": false})
	sameJSON(t, "volumes", oldSpec["volumes"], []any{map[string]any{"name": "data", "emptyDir": map[string]any{}}})

	// Solution: the same Deployment with the three Pod-level settings.
	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"Deployment/ledger-writer"})
	testutil.Equal(t, len(sol.deleted), 0)
	deploy := sol.objs["Deployment/ledger-writer"]
	sameJSON(t, "solution securityContext", mock02PodSpec(t, deploy)["securityContext"], map[string]any{"runAsUser": 10001, "runAsGroup": 20001, "fsGroup": 30001})
	wantDeploy := mock02Clone(t, old)
	mock02PodSpec(t, wantDeploy)["securityContext"] = map[string]any{"runAsUser": 10001, "runAsGroup": 20001, "fsGroup": 30001}
	sameJSON(t, "solution Deployment", deploy, wantDeploy)

	crit := mock02Criteria(p)
	ref := model.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "${namespace}", Name: "ledger-writer"}
	for _, id := range mock02Order["fsgroup-001"] {
		testutil.Equal(t, crit[id].Target, ref)
	}
	testutil.Equal(t, crit["ready"].Kind, model.CriterionReady)
	sameJSON(t, "ready args", crit["ready"].Args, map[string]any{"replicas": 1})
	testutil.Equal(t, crit["ready"].Timeout, 90*time.Second)
	testutil.Equal(t, crit["ready"].DependsOn == nil, true)
	for id, want := range map[string]map[string]any{
		"run-as-user":  {"containers": []any{map[string]any{"name": "app", "run_as_user": 10001}}},
		"run-as-group": {"containers": []any{map[string]any{"name": "app", "run_as_group": 20001}}},
		"fs-group":     {"pod": map[string]any{"fs_group": 30001}},
	} {
		testutil.Equal(t, crit[id].Kind, model.CriterionSecurityContext)
		sameJSON(t, id+" args", crit[id].Args, want)
		testutil.Equal(t, crit[id].DependsOn == nil, true)
	}
	for id, want := range map[string]map[string]any{
		"process-uid": {"behavior": map[string]any{"container": "app", "uid": 10001}},
		"process-gid": {"behavior": map[string]any{"container": "app", "gid": 20001}},
	} {
		testutil.Equal(t, crit[id].Kind, model.CriterionSecurityContext)
		sameJSON(t, id+" args", crit[id].Args, want)
		testutil.Equal(t, crit[id].DependsOn, []string{"ready"})
	}
	testutil.Equal(t, crit["volume-write"].Kind, model.CriterionLogs)
	sameJSON(t, "volume-write args", crit["volume-write"].Args, map[string]any{"container": "app", "matches": []any{"(?m)^write ok$"}, "wait": true})
	testutil.Equal(t, crit["volume-write"].DependsOn, []string{"ready"})
	testutil.Equal(t, crit["volume-write"].Timeout, 30*time.Second)

	// Cases: the solution Deployment with exactly one named mistake.
	sc := func(o map[string]any) map[string]any { return mock02PodSpec(t, o)["securityContext"].(map[string]any) }
	mutations := map[string]func(map[string]any){
		"root-with-fsgroup": func(o map[string]any) {
			delete(sc(o), "runAsUser")
			delete(sc(o), "runAsGroup")
		},
		"no-fsgroup":      func(o map[string]any) { delete(sc(o), "fsGroup") },
		"no-run-as-group": func(o map[string]any) { delete(sc(o), "runAsGroup") },
		"wrong-fsgroup":   func(o map[string]any) { sc(o)["fsGroup"] = 20001 },
		"supplemental-instead": func(o map[string]any) {
			delete(sc(o), "fsGroup")
			sc(o)["supplementalGroups"] = []any{30001}
		},
		"alternative-container-level": func(o map[string]any) {
			delete(sc(o), "runAsUser")
			delete(sc(o), "runAsGroup")
			sc(o)["runAsNonRoot"] = true
			mock02PodContainer(t, map[string]any{"spec": mock02PodSpec(t, o)}, false, "app")["securityContext"] = map[string]any{"runAsUser": 10001, "runAsGroup": 20001}
		},
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for _, c := range p.Cases {
		mutate, ok := mutations[c.ID]
		if !ok {
			t.Fatalf("no contract for case %s", c.ID)
		}
		got, del := mock02Case(t, p, c.ID, "Deployment/ledger-writer")
		testutil.Equal(t, len(del), 0)
		want := mock02Clone(t, deploy)
		mutate(want)
		sameJSON(t, c.ID, got, want)

		// The criteria this case earns, derived from the effective settings:
		// the process runs as the user and group of the container (else the
		// Pod), gid 0 without a group, and can write /data when it is not
		// root and holds group 30001 (as its gid, as fsGroup or as a
		// supplemental group).
		podCtx := sc(got)
		ctr := map[string]any{}
		if cc, ok := mock02PodContainer(t, map[string]any{"spec": mock02PodSpec(t, got)}, false, "app")["securityContext"].(map[string]any); ok {
			ctr = cc
		}
		eff := func(key string) (int, bool) {
			if v, ok := ctr[key]; ok {
				return int(v.(float64)), true
			}
			if v, ok := podCtx[key]; ok {
				return int(v.(float64)), true
			}
			return 0, false
		}
		uid, uidSet := eff("runAsUser")
		gid, gidSet := eff("runAsGroup")
		fsGroup, _ := podCtx["fsGroup"].(float64)
		inGroup := gid == 30001 || int(fsGroup) == 30001
		if supp, ok := podCtx["supplementalGroups"].([]any); ok {
			for _, g := range supp {
				inGroup = inGroup || int(g.(float64)) == 30001
			}
		}
		pass := map[string]bool{
			"ready":        true,
			"run-as-user":  uidSet && uid == 10001,
			"run-as-group": gidSet && gid == 20001,
			"fs-group":     int(fsGroup) == 30001,
			"process-uid":  uid == 10001,
			"process-gid":  gid == 20001,
			"volume-write": uid != 0 && inGroup,
		}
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

// ---------------------------------------------------------- pod-log-rbac-001

// mock02RBACAllowed answers a SubjectAccessReview for a ServiceAccount from
// the Roles, ClusterRoles and bindings of an object set (key Kind/name), the
// way the RBAC authorizer does for the rules the package uses: a RoleBinding
// grants within its namespace, a ClusterRoleBinding everywhere; a rule
// matches a resource by name, by "*" or, for a subresource, by "*/<subresource>" (the RBAC authorizer has no "pods/*" form).
func mock02RBACAllowed(state map[string]map[string]any, saNS, sa, namespace, verb, resource, subresource string) bool {
	full := resource
	if subresource != "" {
		full += "/" + subresource
	}
	subjectIs := func(b map[string]any) bool {
		for _, s := range b["subjects"].([]any) {
			m := s.(map[string]any)
			if m["kind"] == "ServiceAccount" && m["name"] == sa && m["namespace"] == saNS {
				return true
			}
		}
		return false
	}
	grants := func(role map[string]any) bool {
		rules, _ := role["rules"].([]any)
		for _, r := range rules {
			rule := r.(map[string]any)
			has := func(key, want string) bool {
				l, _ := rule[key].([]any)
				for _, v := range l {
					if v == want || v == "*" {
						return true
					}
				}
				return false
			}
			if names, _ := rule["resourceNames"].([]any); len(names) > 0 || !has("apiGroups", "") || !has("verbs", verb) {
				continue
			}
			resources, _ := rule["resources"].([]any)
			for _, rs := range resources {
				r := rs.(string)
				if r == "*" || r == full || (subresource != "" && r == "*/"+subresource) {
					return true
				}
			}
		}
		return false
	}
	for key, obj := range state {
		var bindingNS string
		switch {
		case strings.HasPrefix(key, "RoleBinding/"):
			meta, _ := obj["metadata"].(map[string]any)
			bindingNS, _ = meta["namespace"].(string)
			if namespace == "" || bindingNS != namespace {
				continue
			}
		case strings.HasPrefix(key, "ClusterRoleBinding/"):
		default:
			continue
		}
		if !subjectIs(obj) {
			continue
		}
		roleRef := obj["roleRef"].(map[string]any)
		role, ok := state[fmt.Sprint(roleRef["kind"])+"/"+fmt.Sprint(roleRef["name"])]
		if ok && grants(role) {
			return true
		}
	}
	return false
}

func TestMock02PodLogRBACContracts(t *testing.T) {
	p := loadGroup(t, []string{"pod-log-rbac-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-pod-log-rbac-001-a jk-pod-log-rbac-001-b]")
	testutil.Equal(t, p.Scope.ClusterResources, []model.ObjectRef{
		{APIVersion: "rbac.authorization.k8s.io/v1", Kind: "ClusterRole", Name: "jk-pod-lister"},
		{APIVersion: "rbac.authorization.k8s.io/v1", Kind: "ClusterRoleBinding", Name: "jk-pod-lister"},
	})

	// Setup: a ServiceAccount whose access is too wide in two places.
	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"ServiceAccount/log-viewer", "Role/pod-access", "RoleBinding/pod-access", "ClusterRole/jk-pod-lister", "ClusterRoleBinding/jk-pod-lister"})
	for _, key := range setup.order {
		if !strings.HasPrefix(key, "ClusterRole") {
			testutil.Equal(t, nestedString(t, setup.objs[key], "metadata", "namespace"), ns)
		}
	}
	rule := func(group string, resources []any, verbs ...string) map[string]any {
		vs := make([]any, len(verbs))
		for i, v := range verbs {
			vs[i] = v
		}
		return map[string]any{"apiGroups": []any{group}, "resources": resources, "verbs": vs}
	}
	sameJSON(t, "setup Role rules", setup.objs["Role/pod-access"]["rules"], []any{rule("", []any{"pods"}, "get", "list", "watch", "delete")})
	sameJSON(t, "setup ClusterRole rules", setup.objs["ClusterRole/jk-pod-lister"]["rules"], []any{rule("", []any{"pods"}, "get", "list")})
	subject := func(name string) []any {
		return []any{map[string]any{"kind": "ServiceAccount", "name": name, "namespace": ns}}
	}
	sameJSON(t, "setup RoleBinding", map[string]any{"subjects": setup.objs["RoleBinding/pod-access"]["subjects"], "roleRef": setup.objs["RoleBinding/pod-access"]["roleRef"]},
		map[string]any{"subjects": subject("log-viewer"), "roleRef": map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "Role", "name": "pod-access"}})
	sameJSON(t, "setup ClusterRoleBinding", map[string]any{"subjects": setup.objs["ClusterRoleBinding/jk-pod-lister"]["subjects"], "roleRef": setup.objs["ClusterRoleBinding/jk-pod-lister"]["roleRef"]},
		map[string]any{"subjects": subject("log-viewer"), "roleRef": map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": "jk-pod-lister"}})

	// Criteria: eight authorization criteria on the ServiceAccounts.
	crit := mock02Criteria(p)
	logViewer := model.ObjectRef{APIVersion: "v1", Kind: "ServiceAccount", Namespace: "${namespace}", Name: "log-viewer"}
	type chk = map[string]any
	wantChecks := map[string][]any{
		"get-pods":      {chk{"verb": "get", "resource": "pods", "allowed": true}},
		"get-logs":      {chk{"verb": "get", "resource": "pods", "subresource": "log", "allowed": true}},
		"no-list-watch": {chk{"verb": "list", "resource": "pods", "allowed": false}, chk{"verb": "watch", "resource": "pods", "allowed": false}},
		"no-delete":     {chk{"verb": "delete", "resource": "pods", "allowed": false}, chk{"verb": "deletecollection", "resource": "pods", "allowed": false}},
		"no-exec":       {chk{"verb": "create", "resource": "pods", "subresource": "exec", "allowed": false}, chk{"verb": "get", "resource": "pods", "subresource": "exec", "allowed": false}},
		"one-namespace": {
			chk{"verb": "get", "resource": "pods", "namespace": "kube-system", "allowed": false},
			chk{"verb": "get", "resource": "pods", "subresource": "log", "namespace": "kube-system", "allowed": false},
			chk{"verb": "get", "resource": "pods", "cluster_scope": true, "allowed": false},
		},
		"nothing-else": {chk{"verb": "get", "resource": "secrets", "allowed": false}, chk{"verb": "get", "resource": "configmaps", "allowed": false}, chk{"verb": "get", "resource": "services", "allowed": false}},
		"default-sa":   {chk{"verb": "get", "resource": "pods", "allowed": false}, chk{"verb": "get", "resource": "pods", "subresource": "log", "allowed": false}},
	}
	for _, id := range mock02Order["pod-log-rbac-001"] {
		c := crit[id]
		testutil.Equal(t, c.Kind, model.CriterionAuthorization)
		testutil.Equal(t, c.DependsOn == nil, true)
		want := logViewer
		if id == "default-sa" {
			want.Name = "default"
		}
		testutil.Equal(t, c.Target, want)
		sameJSON(t, id+" args", c.Args, map[string]any{"checks": wantChecks[id]})
	}

	// The effective rights of every state, evaluated offline with the RBAC
	// rules, must give each stage its expected vector.
	evaluate := func(label string, state map[string]map[string]any, expected map[string]string) {
		t.Helper()
		for id, checks := range wantChecks {
			sa := "log-viewer"
			if id == "default-sa" {
				sa = "default"
			}
			ok := true
			for _, raw := range checks {
				ch := raw.(chk)
				namespace := ns
				if n, _ := ch["namespace"].(string); n != "" {
					namespace = n
				}
				if cs, _ := ch["cluster_scope"].(bool); cs {
					namespace = ""
				}
				sub, _ := ch["subresource"].(string)
				got := mock02RBACAllowed(state, ns, sa, namespace, ch["verb"].(string), ch["resource"].(string), sub)
				if got != ch["allowed"].(bool) {
					ok = false
				}
			}
			status := model.StatusFail
			if ok {
				status = model.StatusPass
			}
			if expected[id] != status {
				t.Errorf("%s criterion %s: the objects earn %s, expected %s", label, id, status, expected[id])
			}
		}
	}
	state := map[string]map[string]any{}
	for key, o := range setup.objs {
		state[key] = o
	}
	evaluate("initial", state, p.InitialExpected)

	apply := func(actions []model.Action) map[string]map[string]any {
		t.Helper()
		next := map[string]map[string]any{}
		for key, o := range setup.objs {
			next[key] = o
		}
		steps, objs := mock02Steps(t, p, actions)
		for _, s := range steps {
			switch {
			case strings.HasPrefix(s, "delete "):
				delete(next, strings.TrimPrefix(s, "delete "))
			case strings.HasPrefix(s, "apply "):
				key := strings.TrimPrefix(s, "apply ")
				next[key] = objs[key]
			default:
				t.Fatalf("unexpected step %q", s)
			}
		}
		return next
	}
	solved := apply(p.Solution)
	evaluate("solution", solved, func() map[string]string {
		all := map[string]string{}
		for _, id := range mock02Order["pod-log-rbac-001"] {
			all[id] = model.StatusPass
		}
		return all
	}())
	sameJSON(t, "solution Role rules", solved["Role/pod-access"]["rules"], []any{rule("", []any{"pods"}, "get"), rule("", []any{"pods/log"}, "get")})
	if _, ok := solved["ClusterRoleBinding/jk-pod-lister"]; ok {
		t.Error("the solution leaves the ClusterRoleBinding")
	}
	if _, ok := solved["RoleBinding/pod-access"]; !ok {
		t.Error("the solution removes the RoleBinding")
	}

	// Cases: each differs from the solution in the named way only.
	wantRules := map[string][]any{
		"logs-added-only":      {rule("", []any{"pods"}, "get", "list", "watch", "delete"), rule("", []any{"pods/log"}, "get")},
		"exec-added":           {rule("", []any{"pods"}, "get"), rule("", []any{"pods/log", "pods/exec"}, "get")},
		"cluster-binding-kept": {rule("", []any{"pods"}, "get"), rule("", []any{"pods/log"}, "get")},
		"bound-to-default":     {rule("", []any{"pods"}, "get"), rule("", []any{"pods/log"}, "get")},
		"all-resources":        {rule("", []any{"*"}, "get")},
	}
	for _, c := range p.Cases {
		after := apply(c.Actions)
		evaluate("case "+c.ID, after, c.Expected)
		_, crb := after["ClusterRoleBinding/jk-pod-lister"]
		switch c.ID {
		case "cluster-binding-kept", "logs-added-only":
			testutil.Equal(t, crb, true)
		default:
			testutil.Equal(t, crb, false)
		}
		if rules, ok := wantRules[c.ID]; ok {
			sameJSON(t, c.ID+" Role rules", after["Role/pod-access"]["rules"], rules)
		}
		if c.ID == "bound-to-default" {
			sameJSON(t, c.ID+" RoleBinding subjects", after["RoleBinding/pod-access"]["subjects"], []any{map[string]any{"kind": "ServiceAccount", "name": "default", "namespace": ns}})
		}
	}
}

// ------------------------------------------------------------------ coverage

// TestMock02ContentCoverage pins the design-build-2, deployment-2,
// observability-2 and environment-security-2 groups of curriculum/coverage.yaml.
func TestMock02ContentCoverage(t *testing.T) {
	want := map[string]struct {
		domain   string
		points   int
		problems []string
	}{
		"design-build-2":         {model.DomainDesignBuild, 16, mock02DesignBuildIDs},
		"deployment-2":           {model.DomainDeployment, 15, mock02DeploymentIDs},
		"observability-2":        {model.DomainObservability, 10, mock02ObservabilityIDs},
		"environment-security-2": {model.DomainEnvironmentSecurity, 25, mock02SecurityIDs},
		"networking-2":           {model.DomainNetworking, 14, mock02NetworkingIDs},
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
	testutil.Equal(t, found, map[string]int{"design-build-2": 1, "deployment-2": 1, "observability-2": 1, "environment-security-2": 1, "networking-2": 1})
}

// ------------------------------------------------------------ headless-001

const (
	headlessWebScript    = `mkdir -p /www && echo "hello from $(hostname)" > /www/index.html && exec httpd -f -p 8080 -h /www`
	headlessReaderScript = `while true; do for n in web-0 web-1; do if b=$(wget -qO- -T 2 "http://$n.web:8080/" 2>/dev/null); then echo "reader: $n answered $b"; else echo "reader: $n unreachable"; fi; done; sleep 2; done`
)

func headlessService(ns string) map[string]any {
	return map[string]any{
		"apiVersion": "v1", "kind": "Service",
		"metadata": map[string]any{"name": "web", "namespace": ns},
		"spec": map[string]any{
			"clusterIP": "None",
			"selector":  npLabels("app", "web"),
			"ports":     []any{map[string]any{"name": "http", "port": 8080, "targetPort": 8080, "protocol": "TCP"}},
		},
	}
}

func TestMock02HeadlessContracts(t *testing.T) {
	p := loadGroup(t, []string{"headless-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-headless-001-a jk-headless-001-b]")
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)
	testutil.Equal(t, len(p.Scope.Namespaces), 0)

	// Setup: the StatefulSet that names a governing Service `web` which does
	// not exist, and the reader that asks for the Pod DNS names. No Service.
	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"StatefulSet/web", "Deployment/reader"})
	testutil.Equal(t, len(setup.deleted), 0)
	sts := setup.objs["StatefulSet/web"]
	testutil.Equal(t, nestedString(t, sts, "metadata", "namespace"), ns)
	testutil.Equal(t, nestedString(t, sts, "spec", "replicas"), "2")
	testutil.Equal(t, nestedString(t, sts, "spec", "serviceName"), "web")
	sameJSON(t, "statefulset selector", nestedMap(t, sts, "spec", "selector")["matchLabels"], npLabels("app", "web"))
	sameJSON(t, "statefulset labels", nestedMap(t, sts, "spec", "template", "metadata")["labels"], npLabels("app", "web"))
	web := appContainer(t, "web", sts)
	testutil.Equal(t, web["name"], any("web"))
	testutil.Equal(t, web["image"], any(mock02Image))
	testutil.Equal(t, web["imagePullPolicy"], any("Never"))
	sameJSON(t, "web command", web["command"], []any{"sh", "-c", headlessWebScript})
	sameJSON(t, "web ports", web["ports"], []any{map[string]any{"name": "http", "containerPort": 8080}})
	if _, has := web["readinessProbe"]; has {
		t.Error("web must not declare a readinessProbe")
	}
	reader := setup.objs["Deployment/reader"]
	testutil.Equal(t, nestedString(t, reader, "metadata", "namespace"), ns)
	rc := mock02DeployContainerNamed(t, reader, "reader")
	testutil.Equal(t, rc["image"], any(mock02Image))
	testutil.Equal(t, rc["imagePullPolicy"], any("Never"))
	sameJSON(t, "reader command", rc["command"], []any{"sh", "-c", headlessReaderScript})

	// Solution: one headless Service.
	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"Service/web"})
	testutil.Equal(t, len(sol.deleted), 0)
	sameJSON(t, "solution Service", sol.objs["Service/web"], headlessService(ns))

	// Criteria.
	crit := mock02Criteria(p)
	stsRef := model.ObjectRef{APIVersion: "apps/v1", Kind: "StatefulSet", Namespace: "${namespace}", Name: "web"}
	svcRef := model.ObjectRef{APIVersion: "v1", Kind: "Service", Namespace: "${namespace}", Name: "web"}
	readerRef := model.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "${namespace}", Name: "reader"}
	c := crit["web-ready"]
	testutil.Equal(t, c.Kind, model.CriterionReady)
	testutil.Equal(t, c.Target, stsRef)
	sameJSON(t, "web-ready args", c.Args, map[string]any{"replicas": 2})
	testutil.Equal(t, c.Timeout, 90*time.Second)
	testutil.Equal(t, len(c.DependsOn), 0)
	for id, fields := range map[string][]any{
		"headless": {map[string]any{"path": "spec.clusterIP", "equals": "None"}},
		"selector": {map[string]any{"path": "spec.selector", "equals": map[string]any{"app": "web"}}},
		"port":     {map[string]any{"path": "spec.ports[name=http].port", "equals": 8080}},
	} {
		c := crit[id]
		testutil.Equal(t, c.Kind, model.CriterionField)
		testutil.Equal(t, c.Target, svcRef)
		sameJSON(t, id+" args", c.Args, map[string]any{"fields": fields})
		testutil.Equal(t, len(c.DependsOn), 0)
	}
	c = crit["service-answers"]
	testutil.Equal(t, c.Kind, model.CriterionHTTP)
	testutil.Equal(t, c.Target, svcRef)
	sameJSON(t, "service-answers args", c.Args, map[string]any{"port": 8080, "path": "/", "body_marker": "hello from web-"})
	testutil.Equal(t, c.DependsOn, []string{"web-ready", "selector"})
	testutil.Equal(t, c.Timeout, 60*time.Second)
	c = crit["pod-dns"]
	testutil.Equal(t, c.Kind, model.CriterionLogs)
	testutil.Equal(t, c.Target, readerRef)
	sameJSON(t, "pod-dns args", c.Args, map[string]any{"container": "reader", "wait": true, "matches": []any{
		"(?m)^reader: web-0 answered hello from web-0$", "(?m)^reader: web-1 answered hello from web-1$"}})
	testutil.Equal(t, c.DependsOn, []string{"headless", "selector"})
	testutil.Equal(t, c.Timeout, 60*time.Second)

	// Cases: the solution Service with exactly one named mistake.
	mutations := map[string]func(o map[string]any){
		"cluster-ip":     func(o map[string]any) { delete(mock02Specs(t, o, "spec"), "clusterIP") },
		"wrong-selector": func(o map[string]any) { mock02Specs(t, o, "spec")["selector"] = npLabels("app", "web-server") },
		"extra-selector-label": func(o map[string]any) {
			mock02Specs(t, o, "spec")["selector"] = npLabels("app", "web", "tier", "frontend")
		},
		"other-name": func(o map[string]any) { mock02Specs(t, o, "metadata")["name"] = "web-headless" },
		"wrong-port": func(o map[string]any) {
			mock02Specs(t, o, "spec")["ports"] = []any{map[string]any{"name": "http", "port": 80, "targetPort": 8080, "protocol": "TCP"}}
		},
		"alternative-named-target-port": func(o map[string]any) {
			spec := mock02Specs(t, o, "spec")
			spec["ports"] = []any{map[string]any{"name": "http", "port": 8080, "targetPort": "http", "protocol": "TCP"}}
			spec["publishNotReadyAddresses"] = true
		},
	}
	testutil.Equal(t, len(mutations), len(p.Cases))
	for _, cs := range p.Cases {
		mutate, ok := mutations[cs.ID]
		if !ok {
			t.Fatalf("no contract for case %s", cs.ID)
		}
		g := mock02Group(t, p, cs.ID, cs.Actions)
		testutil.Equal(t, len(g.deleted), 0)
		want := mock02Clone(t, headlessService(ns))
		mutate(want)
		testutil.Equal(t, len(g.order), 1)
		sameJSON(t, cs.ID+" Service", g.objs[g.order[0]], want)

		// The criteria this Service earns, derived from its facts. A Service
		// named other than `web` leaves every criterion on Service web without
		// an object.
		svc := g.objs[g.order[0]]
		exists := nestedString(t, svc, "metadata", "name") == "web"
		spec := mock02Specs(t, svc, "spec")
		clusterIP, _ := spec["clusterIP"].(string)
		sel, _ := spec["selector"].(map[string]any)
		headless := exists && clusterIP == "None"
		selector := exists && len(sel) == 1 && sel["app"] == any("web")
		selects := exists && len(sel) > 0
		for k, v := range sel {
			if k != "app" || v != any("web") {
				selects = false
			}
		}
		var portOK, reaches bool
		for _, raw := range spec["ports"].([]any) {
			pm := raw.(map[string]any)
			if fmt.Sprint(pm["port"]) == "8080" {
				reaches = exists && (fmt.Sprint(pm["targetPort"]) == "8080" || pm["targetPort"] == any("http"))
				portOK = exists && pm["name"] == any("http")
			}
		}
		pass := map[string]bool{
			"web-ready":       true,
			"headless":        headless,
			"selector":        selector,
			"port":            portOK,
			"service-answers": selector && reaches && selects,
			"pod-dns":         headless && selector && selects,
		}
		for id, ok := range pass {
			status := model.StatusFail
			if ok {
				status = model.StatusPass
			}
			if cs.Expected[id] != status {
				t.Errorf("case %s criterion %s: the Service earns %s, expected %s", cs.ID, id, status, cs.Expected[id])
			}
		}
	}

	// Initial state: no Service, so only the StatefulSet criterion passes.
	for _, id := range mock02Order["headless-001"] {
		want := model.StatusFail
		if id == "web-ready" {
			want = model.StatusPass
		}
		if p.InitialExpected[id] != want {
			t.Errorf("initial %s = %s, want %s", id, p.InitialExpected[id], want)
		}
	}

	// README: states the objects and carries no number that contradicts the
	// graded values.
	readme := string(p.Files["setup/provided/README.txt"])
	for _, lit := range []string{"StatefulSet web", "Deployment reader", "web-0.web", "port 8080", "reader: web-0 answered hello from web-0"} {
		if !strings.Contains(readme, lit) {
			t.Errorf("the handout must state %q", lit)
		}
	}
	for _, bad := range []string{"suggested", "Suggested", "recommended"} {
		if strings.Contains(readme, bad) {
			t.Errorf("the handout has boilerplate %q", bad)
		}
	}
	expl := string(p.Files["explanation.ko.md"])
	for _, lit := range []string{"clusterIP: None", "serviceName", "web-0.web", "kubectl get endpointslice", "cluster-ip", "wrong-selector", "extra-selector-label", "other-name", "wrong-port",
		"alternative-named-target-port", "web-ready", "headless", "selector", "port", "service-answers", "pod-dns",
		"https://kubernetes.io/docs/concepts/services-networking/service/#headless-services",
		"https://kubernetes.io/docs/concepts/workloads/controllers/statefulset/#stable-network-id"} {
		if !strings.Contains(expl, lit) {
			t.Errorf("the explanation must mention %q", lit)
		}
	}
}

// mock02DeployContainerNamed returns the container with the given name of a
// Deployment's Pod template.
func mock02DeployContainerNamed(t *testing.T, deploy map[string]any, name string) map[string]any {
	t.Helper()
	return mock02PodContainer(t, map[string]any{"spec": mock02PodSpec(t, deploy)}, false, name)
}

// -------------------------------------------------------- egress-policy-001

const (
	egressDBScript    = `mkdir -p /www /adm && printf db-ok > /www/index.html && printf db-admin-ok > /adm/index.html && httpd -p 9090 -h /adm && exec httpd -f -p 8080 -h /www`
	egressCacheScript = `mkdir -p /www && printf cache-ok > /www/index.html && exec httpd -f -p 8080 -h /www`
	egressExtScript   = `mkdir -p /www && printf ext-db-ok > /www/index.html && exec httpd -f -p 8080 -h /www`
	egressSleepScript = `exec sleep 86400`
)

// egressPod is a Pod identity of the offline evaluator.
type egressPod struct {
	ns     string
	labels map[string]string
}

// egressMatchSelector reports whether a LabelSelector (matchLabels and
// matchExpressions; an empty selector matches everything) matches labels.
func egressMatchSelector(t *testing.T, sel any, labels map[string]string) bool {
	t.Helper()
	m, _ := sel.(map[string]any)
	for k, v := range m {
		switch k {
		case "matchLabels":
			for lk, lv := range v.(map[string]any) {
				if labels[lk] != fmt.Sprint(lv) {
					return false
				}
			}
		case "matchExpressions":
			for _, raw := range v.([]any) {
				e := raw.(map[string]any)
				key, op := fmt.Sprint(e["key"]), fmt.Sprint(e["operator"])
				val, has := labels[key]
				in := false
				for _, x := range e["values"].([]any) {
					in = in || fmt.Sprint(x) == val
				}
				switch op {
				case "In":
					if !has || !in {
						return false
					}
				case "NotIn":
					if has && in {
						return false
					}
				case "Exists":
					if !has {
						return false
					}
				case "DoesNotExist":
					if has {
						return false
					}
				default:
					t.Fatalf("selector operator %q is not modelled", op)
				}
			}
		default:
			t.Fatalf("selector field %q is not modelled", k)
		}
	}
	return true
}

// egressAllowed models the egress side of NetworkPolicy for a connection from
// src to dst (after the Service's DNAT): a Pod that no Egress policy selects
// may go anywhere; otherwise a rule of some selecting policy must match the
// destination and the port. Only ports and TCP/UDP peers by podSelector and
// namespaceSelector are modelled (every package policy uses nothing else).
func egressAllowed(t *testing.T, policies []map[string]any, src, dst egressPod, port int, proto string) bool {
	t.Helper()
	selected := false
	for _, pol := range policies {
		if nestedString(t, pol, "metadata", "namespace") != src.ns {
			continue
		}
		spec := mock02Specs(t, pol, "spec")
		isEgress := false
		for _, ty := range spec["policyTypes"].([]any) {
			isEgress = isEgress || ty == any("Egress")
		}
		if !isEgress || !egressMatchSelector(t, spec["podSelector"], src.labels) {
			continue
		}
		selected = true
		rules, _ := spec["egress"].([]any)
		for _, raw := range rules {
			rule := raw.(map[string]any)
			peerOK := true
			if peers, ok := rule["to"].([]any); ok && len(peers) > 0 {
				peerOK = false
				for _, pr := range peers {
					peer := pr.(map[string]any)
					if _, ok := peer["ipBlock"]; ok {
						t.Fatal("ipBlock is not modelled")
					}
					nsSel, hasNS := peer["namespaceSelector"]
					podSel, hasPod := peer["podSelector"]
					ok := true
					if hasNS {
						ok = ok && egressMatchSelector(t, nsSel, map[string]string{"kubernetes.io/metadata.name": dst.ns})
					} else {
						ok = ok && dst.ns == src.ns // a podSelector alone stays in the policy's namespace
					}
					if hasPod {
						ok = ok && egressMatchSelector(t, podSel, dst.labels)
					}
					peerOK = peerOK || ok
				}
			}
			portOK := true
			if ports, ok := rule["ports"].([]any); ok && len(ports) > 0 {
				portOK = false
				for _, pr := range ports {
					pm := pr.(map[string]any)
					pp := fmt.Sprint(pm["protocol"])
					if pp == "<nil>" {
						pp = "TCP"
					}
					portOK = portOK || (pp == proto && fmt.Sprint(pm["port"]) == fmt.Sprint(port))
				}
			}
			if peerOK && portOK {
				return true
			}
		}
	}
	return !selected
}

// egressVector derives the status of every criterion of egress-policy-001
// from the policies in force, following the checker's rules: an allow
// expectation connects when the source resolves the name and may reach the
// Pod; a deny expectation holds only if the denied source resolved the name
// (a DNS failure is FAIL because the control source resolved) and timed out
// at every ready Pod while the control source in the unrestricted namespace
// connected; criteria behind a FAILed prerequisite FAIL.
func egressVector(t *testing.T, ns string, policies []map[string]any) map[string]string {
	t.Helper()
	ext := ns + "-ext"
	dns := egressPod{"kube-system", map[string]string{"k8s-app": "kube-dns"}}
	db := egressPod{ns, map[string]string{"app": "db", "role": "db"}}
	cache := egressPod{ns, map[string]string{"app": "cache", "role": "cache"}}
	extDB := egressPod{ext, map[string]string{"app": "ext-db", "role": "db"}}
	app := egressPod{ns, map[string]string{"role": "app"}}
	batch := egressPod{ns, map[string]string{"role": "batch"}}
	control := egressPod{ext, map[string]string{"role": "control"}}

	resolves := func(src egressPod) bool { return egressAllowed(t, policies, src, dns, 53, "UDP") }
	reaches := func(src, dst egressPod, port int) bool {
		return resolves(src) && egressAllowed(t, policies, src, dst, port, "TCP")
	}
	// The control source lives in a namespace without any policy.
	for _, dst := range []egressPod{db, cache, extDB} {
		if !reaches(control, dst, 8080) {
			t.Fatalf("the control source must reach %v: policies in %s must not select it", dst, ext)
		}
	}
	if !reaches(control, db, 9090) {
		t.Fatal("the control source must reach db on 9090")
	}
	// A deny expectation holds when the source resolves and does not connect.
	blocked := func(src, dst egressPod, port int) bool {
		return resolves(src) && !egressAllowed(t, policies, src, dst, port, "TCP")
	}

	got := map[string]bool{"db-ready": true, "cache-ready": true}
	got["db-reachable"] = reaches(app, db, 8080)
	got["batch-reachable"] = reaches(batch, db, 8080)
	got["cache-blocked"] = got["db-reachable"] && blocked(app, cache, 8080)
	got["admin-blocked"] = got["db-reachable"] && blocked(app, db, 9090)
	got["other-ns-blocked"] = got["db-reachable"] && blocked(app, extDB, 8080)
	got["batch-cache-blocked"] = got["batch-reachable"] && blocked(batch, cache, 8080)
	out := map[string]string{}
	for id, ok := range got {
		out[id] = model.StatusFail
		if ok {
			out[id] = model.StatusPass
		}
	}
	return out
}

func egressPolicies(ns string, podSel map[string]any) (deny, dns, db map[string]any) {
	deny = npPolicy(ns, "default-deny-egress", map[string]any{}, []any{"Egress"}, nil, nil)
	dns = npPolicy(ns, "allow-dns", podSel, []any{"Egress"}, nil, []any{egressDNSRule()})
	db = npPolicy(ns, "allow-db", podSel, []any{"Egress"}, nil, []any{egressDBRule(npSel("role", "db"), npPorts([2]any{"TCP", 8080}))})
	return deny, dns, db
}

func egressDNSRule() map[string]any {
	return map[string]any{
		"to":    []any{map[string]any{"namespaceSelector": npSel("kubernetes.io/metadata.name", "kube-system")}},
		"ports": npPorts([2]any{"UDP", 53}, [2]any{"TCP", 53}),
	}
}

func egressDBRule(podSel map[string]any, ports []any) map[string]any {
	r := map[string]any{"to": []any{map[string]any{"podSelector": podSel}}}
	if ports != nil {
		r["ports"] = ports
	}
	return r
}

func TestMock02EgressPolicyContracts(t *testing.T) {
	p := loadGroup(t, []string{"egress-policy-001"})[0]
	f, err := problem.Freeze(p, 1)
	testutil.NoError(t, err)
	ns := f.Namespace
	ext := ns + "-ext"
	testutil.Equal(t, fmt.Sprint(p.Parameters["namespace"]), "[jk-egress-policy-001-a jk-egress-policy-001-b]")
	testutil.Equal(t, p.Scope.Namespaces, []string{"${namespace}-ext"})
	testutil.Equal(t, f.Definition.Scope.Namespaces, []string{ext})
	testutil.Equal(t, len(p.Scope.ClusterResources), 0)

	// Setup: db, cache and client in the problem namespace, a second db in
	// the -ext namespace. No NetworkPolicy exists.
	setup := mock02Group(t, p, "setup", p.Setup)
	testutil.Equal(t, setup.order, []string{"Deployment/db", "Service/db", "Deployment/cache", "Service/cache", "Deployment/client", "Deployment/ext-db", "Service/ext-db"})
	testutil.Equal(t, len(setup.deleted), 0)
	type workload struct {
		name, ns, app, role, script string
		ports                       []any
	}
	http := map[string]any{"name": "http", "containerPort": 8080}
	admin := map[string]any{"name": "admin", "containerPort": 9090}
	for _, w := range []workload{
		{"db", ns, "db", "db", egressDBScript, []any{http, admin}},
		{"cache", ns, "cache", "cache", egressCacheScript, []any{http}},
		{"client", ns, "client", "app", egressSleepScript, nil},
		{"ext-db", ext, "ext-db", "db", egressExtScript, []any{http}},
	} {
		d := setup.objs["Deployment/"+w.name]
		testutil.Equal(t, nestedString(t, d, "metadata", "namespace"), w.ns)
		testutil.Equal(t, nestedString(t, d, "spec", "replicas"), "1")
		sameJSON(t, w.name+" selector", nestedMap(t, d, "spec", "selector")["matchLabels"], npLabels("app", w.app))
		sameJSON(t, w.name+" template labels", nestedMap(t, d, "spec", "template", "metadata")["labels"], npLabels("app", w.app, "role", w.role))
		c := appContainer(t, w.name, d)
		testutil.Equal(t, c["name"], any(w.name))
		testutil.Equal(t, c["image"], any(mock02Image))
		testutil.Equal(t, c["imagePullPolicy"], any("Never"))
		sameJSON(t, w.name+" command", c["command"], []any{"sh", "-c", w.script})
		if w.ports != nil {
			sameJSON(t, w.name+" ports", c["ports"], w.ports)
		}
		// No kubelet probe: a default-deny policy must not be able to flip
		// the Pod to NotReady (node-to-Pod traffic is CNI-dependent).
		if _, has := c["readinessProbe"]; has {
			t.Errorf("%s must not declare a readinessProbe", w.name)
		}
	}
	svcSpec := func(app string, ports ...any) map[string]any {
		return map[string]any{"type": "ClusterIP", "selector": npLabels("app", app), "ports": ports}
	}
	sp := func(name string, port int) any {
		return map[string]any{"name": name, "port": port, "targetPort": port, "protocol": "TCP"}
	}
	sameJSON(t, "Service db", setup.objs["Service/db"]["spec"], svcSpec("db", sp("http", 8080), sp("admin", 9090)))
	sameJSON(t, "Service cache", setup.objs["Service/cache"]["spec"], svcSpec("cache", sp("http", 8080)))
	sameJSON(t, "Service ext-db", setup.objs["Service/ext-db"]["spec"], svcSpec("ext-db", sp("http", 8080)))
	testutil.Equal(t, nestedString(t, setup.objs["Service/ext-db"], "metadata", "namespace"), ext)
	for _, n := range []string{"db", "cache"} {
		testutil.Equal(t, nestedString(t, setup.objs["Service/"+n], "metadata", "namespace"), ns)
	}

	// Criteria.
	crit := mock02Criteria(p)
	svcRef := func(ns, name string) model.ObjectRef {
		return model.ObjectRef{APIVersion: "v1", Kind: "Service", Namespace: ns, Name: name}
	}
	for _, r := range []struct{ id, name string }{{"db-ready", "db"}, {"cache-ready", "cache"}} {
		c := crit[r.id]
		testutil.Equal(t, c.Kind, model.CriterionReady)
		testutil.Equal(t, c.Target, model.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "${namespace}", Name: r.name})
		sameJSON(t, r.id+" args", c.Args, map[string]any{"replicas": 1})
		testutil.Equal(t, c.Timeout, 90*time.Second)
		testutil.Equal(t, len(c.DependsOn), 0)
	}
	src := func(role string) map[string]any { return map[string]any{"labels": map[string]any{"role": role}} }
	control := map[string]any{"namespace": "${namespace}-ext", "labels": map[string]any{"role": "control"}}
	allow := func(port int, marker string) map[string]any {
		e := map[string]any{"name": "control-allowed", "expect": "allow", "source": control, "port": port}
		if marker != "" {
			e["http"] = map[string]any{"path": "/", "body_marker": marker}
		}
		return e
	}
	denyExp := func(name, role string, port int) map[string]any {
		return map[string]any{"name": name, "expect": "deny", "source": src(role), "port": port}
	}
	for id, role := range map[string]string{"db-reachable": "app", "batch-reachable": "batch"} {
		c := crit[id]
		testutil.Equal(t, c.Kind, model.CriterionHTTP)
		testutil.Equal(t, c.Target, svcRef("${namespace}", "db"))
		sameJSON(t, id+" args", c.Args, map[string]any{"source": src(role), "port": 8080, "path": "/", "body_marker": "db-ok"})
		testutil.Equal(t, c.DependsOn, []string{"db-ready"})
		testutil.Equal(t, c.Timeout, 60*time.Second)
	}
	for _, r := range []struct {
		id      string
		target  model.ObjectRef
		exps    []any
		depends []string
	}{
		{"cache-blocked", svcRef("${namespace}", "cache"), []any{allow(8080, "cache-ok"), denyExp("app-denied", "app", 8080)}, []string{"cache-ready", "db-reachable"}},
		{"admin-blocked", svcRef("${namespace}", "db"), []any{allow(9090, ""), denyExp("app-denied", "app", 9090)}, []string{"db-ready", "db-reachable"}},
		{"other-ns-blocked", svcRef("${namespace}-ext", "ext-db"), []any{allow(8080, "ext-db-ok"), denyExp("app-denied", "app", 8080)}, []string{"db-reachable"}},
		{"batch-cache-blocked", svcRef("${namespace}", "cache"), []any{allow(8080, "cache-ok"), denyExp("batch-denied", "batch", 8080)}, []string{"cache-ready", "batch-reachable"}},
	} {
		c := crit[r.id]
		testutil.Equal(t, c.Kind, model.CriterionNetworkPolicy)
		testutil.Equal(t, c.Target, r.target)
		sameJSON(t, r.id+" args", c.Args, map[string]any{"expectations": r.exps})
		testutil.Equal(t, c.DependsOn, r.depends)
		testutil.Equal(t, c.Timeout, 60*time.Second)
	}
	// R1: no deny criterion is open without an allow criterion that proves
	// the learner's policy lets the legitimate traffic through, so a policy
	// that blocks everything cannot collect deny points.
	byID := crit
	for _, id := range []string{"cache-blocked", "admin-blocked", "other-ns-blocked", "batch-cache-blocked"} {
		if !dependsOnKind(byID, crit[id], model.CriterionHTTP) {
			t.Errorf("deny criterion %s does not depend on an allow (http) criterion", id)
		}
		if !dependsOnKind(byID, crit[id], model.CriterionReady) {
			t.Errorf("network criterion %s does not depend on a ready criterion", id)
		}
	}
	for _, c := range p.Criteria {
		if bad := reservedSourceLabels(c.Args); len(bad) > 0 {
			t.Errorf("criterion %s uses reserved source labels %v", c.ID, bad)
		}
	}

	// Solution: three policies in the problem namespace, all Pods selected.
	deny, dnsPol, dbPol := egressPolicies(ns, map[string]any{})
	sol := mock02Group(t, p, "solution", p.Solution)
	testutil.Equal(t, sol.order, []string{"NetworkPolicy/default-deny-egress", "NetworkPolicy/allow-dns", "NetworkPolicy/allow-db"})
	testutil.Equal(t, len(sol.deleted), 0)
	sameJSON(t, "default-deny-egress", sol.objs["NetworkPolicy/default-deny-egress"], deny)
	sameJSON(t, "allow-dns", sol.objs["NetworkPolicy/allow-dns"], dnsPol)
	sameJSON(t, "allow-db", sol.objs["NetworkPolicy/allow-db"], dbPol)

	// Cases: each differs from the solution only in its named mistake.
	appSel := npSel("role", "app")
	appDeny, appDNS, appDB := egressPolicies(ns, appSel)
	appDeny = npPolicy(ns, "default-deny-egress", appSel, []any{"Egress"}, nil, nil)
	want := map[string][]map[string]any{
		"deny-all": {deny},
		"dns-only": {deny, dnsPol},
		"any-db-port": {deny, dnsPol,
			npPolicy(ns, "allow-db", map[string]any{}, []any{"Egress"}, nil, []any{egressDBRule(npSel("role", "db"), nil)})},
		"anywhere-8080": {deny, dnsPol,
			npPolicy(ns, "allow-8080-anywhere", map[string]any{}, []any{"Egress"}, nil, []any{map[string]any{"ports": npPorts([2]any{"TCP", 8080})}})},
		"db-any-namespace": {deny, dnsPol,
			npPolicy(ns, "allow-db", map[string]any{}, []any{"Egress"}, nil, []any{map[string]any{
				"to":    []any{map[string]any{"namespaceSelector": map[string]any{}, "podSelector": npSel("role", "db")}},
				"ports": npPorts([2]any{"TCP", 8080})}})},
		"app-only":       {appDeny, appDNS, appDB},
		"allow-app-only": {deny, appDNS, appDB},
		"alternative-single-policy": {
			npPolicy(ns, "egress-rules", map[string]any{}, []any{"Egress"}, nil, []any{
				map[string]any{"ports": npPorts([2]any{"UDP", 53}, [2]any{"TCP", 53})},
				egressDBRule(npSel("role", "db"), npPorts([2]any{"TCP", 8080})),
			})},
		"alternative-match-expressions": {deny,
			npPolicy(ns, "allow-dns", map[string]any{}, []any{"Egress"}, nil, []any{map[string]any{
				"to": []any{map[string]any{
					"namespaceSelector": npSel("kubernetes.io/metadata.name", "kube-system"),
					"podSelector":       npSel("k8s-app", "kube-dns")}},
				"ports": npPorts([2]any{"UDP", 53}, [2]any{"TCP", 53})}}),
			npPolicy(ns, "allow-db", map[string]any{}, []any{"Egress"}, nil, []any{egressDBRule(
				map[string]any{"matchExpressions": []any{map[string]any{"key": "role", "operator": "In", "values": []any{"db"}}}},
				npPorts([2]any{"TCP", 8080}))})},
	}
	testutil.Equal(t, len(want), len(p.Cases))
	for _, c := range p.Cases {
		exp, ok := want[c.ID]
		if !ok {
			t.Fatalf("no contract for case %s", c.ID)
		}
		g := mock02Group(t, p, c.ID, c.Actions)
		testutil.Equal(t, len(g.deleted), 0)
		testutil.Equal(t, len(g.order), len(exp))
		var in []map[string]any
		for i, key := range g.order {
			if !strings.HasPrefix(key, "NetworkPolicy/") {
				t.Errorf("case %s must apply only NetworkPolicies, applies %s", c.ID, key)
			}
			testutil.Equal(t, nestedString(t, g.objs[key], "metadata", "namespace"), ns)
			testutil.Equal(t, key, "NetworkPolicy/"+nestedString(t, exp[i], "metadata", "name"))
			sameJSON(t, c.ID+" "+key, g.objs[key], exp[i])
			in = append(in, g.objs[key])
		}
		// The predicted vector is derived from the policies themselves.
		got := egressVector(t, ns, in)
		for _, id := range mock02Order[p.ID] {
			if c.Expected[id] != got[id] {
				t.Errorf("case %s criterion %s: the policies earn %s, expected %s", c.ID, id, got[id], c.Expected[id])
			}
		}
	}
	// The solution earns everything and the untouched environment is the
	// initial vector.
	var solPolicies []map[string]any
	for _, k := range sol.order {
		solPolicies = append(solPolicies, sol.objs[k])
	}
	for id, st := range egressVector(t, ns, solPolicies) {
		if st != model.StatusPass {
			t.Errorf("the solution fails %s", id)
		}
	}
	for id, st := range egressVector(t, ns, nil) {
		if p.InitialExpected[id] != st {
			t.Errorf("initial %s = %s, the unrestricted namespace gives %s", id, p.InitialExpected[id], st)
		}
	}

	// Gating proof (R1): a policy that blocks everything, or everything but
	// DNS, must not score above the two ready points.
	for _, name := range []string{"deny-all", "dns-only"} {
		for _, c := range p.Cases {
			if c.ID == name && c.ExpectedScore != 2 {
				t.Errorf("case %s must score only the two ready criteria, scores %d", name, c.ExpectedScore)
			}
		}
	}

	// README: states the objects; no number or word that contradicts a graded value.
	readme := string(p.Files["setup/provided/README.txt"])
	for _, lit := range []string{"Deployment db", "Deployment cache", "Deployment client", "role: db", "role: cache", "db-ok", "db-admin-ok", "cache-ok", "ext-db-ok", "port 8080", "port 9090", "${namespace}-ext", "No NetworkPolicy exists yet"} {
		if !strings.Contains(readme, lit) {
			t.Errorf("the handout must state %q", lit)
		}
	}
	for _, bad := range []string{"suggested", "Suggested", "recommended"} {
		if strings.Contains(readme, bad) {
			t.Errorf("the handout has boilerplate %q", bad)
		}
	}
	expl := string(p.Files["explanation.ko.md"])
	for _, lit := range []string{"podSelector: {}", "policyTypes", "kubernetes.io/metadata.name", "kube-system", "53", "kubectl get networkpolicy", "kubectl describe networkpolicy",
		"deny-all", "dns-only", "any-db-port", "anywhere-8080", "db-any-namespace", "app-only", "allow-app-only", "alternative-single-policy", "alternative-match-expressions",
		"db-ready", "cache-ready", "db-reachable", "batch-reachable", "cache-blocked", "admin-blocked", "other-ns-blocked", "batch-cache-blocked",
		"https://kubernetes.io/docs/concepts/services-networking/network-policies/"} {
		if !strings.Contains(expl, lit) {
			t.Errorf("the explanation must mention %q", lit)
		}
	}
}

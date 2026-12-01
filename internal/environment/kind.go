//go:build linux

package environment

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// KindVersion is the kind release JunKloud drives (runtime/versions.lock.yaml).
const KindVersion = "v0.33.0"

// DefaultNodeImage is the kind node image, pinned by digest. It must equal
// tools.kind.node_image in runtime/versions.lock.yaml (unit-tested).
const DefaultNodeImage = "kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5"

// kindNetwork is the Docker network kind attaches nodes to. The API endpoint
// is the control-plane container's address on it, which the JunKloud
// workspace container (on the same network) can reach.
const kindNetwork = "kind"

// Command time limits.
const (
	createTimeout = 10 * time.Minute
	dockerTimeout = time.Minute
)

// HostCompat selects host-compatibility workarounds: a set of modes,
// written as a sorted, comma-separated list ("" is none). They work around
// limitations of particular hosts and are never product defaults: target
// hosts (Docker Desktop, cgroup v2, IPv6-capable kernel) need none. Test
// with Has, not ==, since several modes can be combined.
type HostCompat string

const (
	// HostCompatNone applies no workaround (the default).
	HostCompatNone HostCompat = ""
	// HostCompatCgroupV1 is for Linux hosts still on cgroup v1 that also
	// forbid lowering oom_score_adj (such as the CI sandbox): the kubelet is
	// told not to fail on cgroup v1 (KubeletConfiguration failCgroupV1:
	// false) and containerd keeps oom_score_adj restricted
	// (restrict_oom_score_adj = true).
	HostCompatCgroupV1 HostCompat = "cgroupv1"
	// HostCompatNoIPv6 is for engines whose kernel has IPv6 disabled
	// entirely (booted with ipv6.disable=1, such as the CI sandbox).
	// cloud-provider-kind passes net.ipv6.* sysctls to every load-balancer
	// container it starts, which such a kernel rejects, so no Ingress or
	// LoadBalancer can come up. In this mode cloud-provider-kind runs with a
	// docker CLI wrapper that drops exactly those sysctl flags.
	HostCompatNoIPv6 HostCompat = "no-ipv6"
)

var hostCompatModes = []HostCompat{HostCompatCgroupV1, HostCompatNoIPv6}

// ParseHostCompat parses a comma-separated list of host-compat modes
// ("", "cgroupv1", "no-ipv6", "cgroupv1,no-ipv6"); order and repeats do
// not matter.
func ParseHostCompat(s string) (HostCompat, error) {
	var modes []string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !slices.Contains(hostCompatModes, HostCompat(f)) {
			return HostCompatNone, fmt.Errorf("environment: unknown host compat mode %q (want a comma-separated list of %q and %q)", f, HostCompatCgroupV1, HostCompatNoIPv6)
		}
		if !slices.Contains(modes, f) {
			modes = append(modes, f)
		}
	}
	slices.Sort(modes)
	return HostCompat(strings.Join(modes, ",")), nil
}

// Has reports whether mode is one of c's modes.
func (c HostCompat) Has(mode HostCompat) bool {
	return mode != HostCompatNone && slices.Contains(strings.Split(string(c), ","), string(mode))
}

// kindConfig renders the kind cluster configuration: one control-plane node
// labeled with the environment ID, plus the selected host-compat patches.
//
// Kubelets always use serverTLSBootstrap: their serving certificate is
// requested through a kubernetes.io/kubelet-serving CSR and signed by the
// cluster CA (JunKloud approves only its own nodes' requests, see
// EnsurePlatform), so metrics-server and the API server can verify kubelet
// TLS instead of skipping verification.
func kindConfig(envID string, compat HostCompat) []byte {
	var b strings.Builder
	b.WriteString("kind: Cluster\napiVersion: kind.x-k8s.io/v1alpha4\n")
	if compat.Has(HostCompatCgroupV1) {
		b.WriteString("containerdConfigPatches:\n- |-\n  [plugins.\"io.containerd.grpc.v1.cri\"]\n    restrict_oom_score_adj = true\n")
	}
	b.WriteString("nodes:\n- role: control-plane\n  labels:\n")
	fmt.Fprintf(&b, "    %s: %q\n", LabelEnvironmentID, envID)
	b.WriteString("  kubeadmConfigPatches:\n  - |\n    kind: KubeletConfiguration\n    serverTLSBootstrap: true\n")
	if compat.Has(HostCompatCgroupV1) {
		b.WriteString("    failCgroupV1: false\n")
	}
	return []byte(b.String())
}

// kindCreate creates the cluster for envID. kind writes its kubeconfig only
// to JunKloud's own path (never $KUBECONFIG or ~/.kube/config).
func (m *Manager) kindCreate(ctx context.Context, envID string) error {
	cfgPath := filepath.Join(m.dir, "kind-config.yaml")
	if err := writeFileAtomic(cfgPath, kindConfig(envID, m.hostCompat)); err != nil {
		return err
	}
	m.progress("클러스터 생성 중 (처음에는 노드 이미지를 내려받습니다)")
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()
	_, err := m.runner.Run(ctx, "kind", []string{
		"create", "cluster",
		"--name", ClusterName(envID),
		"--image", m.nodeImage,
		"--config", cfgPath,
		"--kubeconfig", m.KubeconfigPath(),
		"--wait", "5m",
	}, nil)
	if err != nil {
		return fmt.Errorf("environment: create cluster %s: %w", ClusterName(envID), err)
	}
	return nil
}

// kindInternalKubeconfig returns kind's in-network kubeconfig for a cluster
// (printed to stdout; no file is written).
func (m *Manager) kindInternalKubeconfig(ctx context.Context, name string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	res, err := m.runner.Run(ctx, "kind", []string{"get", "kubeconfig", "--internal", "--name", name}, nil)
	if err != nil {
		return nil, err
	}
	return res.Stdout, nil
}

// clusterContainerIDs lists (sorted, full IDs) every container kind labeled
// as a node of the named cluster, running or not.
func (m *Manager) clusterContainerIDs(ctx context.Context, name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	res, err := m.runner.Run(ctx, "docker", []string{
		"ps", "--all", "--quiet", "--no-trunc", "--filter", "label=io.x-k8s.kind.cluster=" + name,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: list node containers: %v", ErrUnavailable, err)
	}
	return parseIDs(res.Stdout), nil
}

// containerIDPattern matches Docker container IDs (full or abbreviated).
var containerIDPattern = regexp.MustCompile(`^[0-9a-f]{12,64}$`)

// node is the part of `docker inspect` JunKloud relies on.
type node struct {
	ID      string
	Name    string
	Running bool
	Cluster string
	Role    string
	IP      string
}

// inspect reads the given containers. A container that no longer exists is
// an identity mismatch: the recorded node is gone.
func (m *Manager) inspect(ctx context.Context, ids []string) ([]node, error) {
	for _, id := range ids {
		// IDs come from the identity file; never let one pass as a flag.
		if !containerIDPattern.MatchString(id) {
			return nil, fmt.Errorf("%w: %q is not a container ID", ErrIdentityMismatch, id)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	res, err := m.runner.Run(ctx, "docker", append([]string{"container", "inspect"}, ids...), nil)
	if err != nil {
		if strings.Contains(string(res.Stderr), "No such container") || strings.Contains(string(res.Stderr), "No such object") {
			return nil, fmt.Errorf("%w: recorded node container missing: %v", ErrIdentityMismatch, err)
		}
		return nil, fmt.Errorf("%w: inspect node containers: %v", ErrUnavailable, err)
	}
	nodes, err := parseContainers(res.Stdout)
	if err != nil {
		return nil, err
	}
	if len(nodes) != len(ids) {
		return nil, fmt.Errorf("%w: inspected %d containers for %d recorded IDs", ErrIdentityMismatch, len(nodes), len(ids))
	}
	return nodes, nil
}

// controlPlane returns the cluster's control-plane node among ids.
func (m *Manager) controlPlane(ctx context.Context, name string, ids []string) (node, error) {
	nodes, err := m.inspect(ctx, ids)
	if err != nil {
		return node{}, err
	}
	for _, n := range nodes {
		if n.Cluster != name {
			return node{}, fmt.Errorf("%w: container %s belongs to cluster %q", ErrIdentityMismatch, n.ID, n.Cluster)
		}
		if n.Role == "control-plane" && n.Running && n.IP != "" {
			return n, nil
		}
	}
	return node{}, fmt.Errorf("%w: cluster %s has no running control-plane on the %q network", ErrRecoveryNeeded, name, kindNetwork)
}

func parseContainers(raw []byte) ([]node, error) {
	var out []struct {
		ID    string `json:"Id"`
		Name  string `json:"Name"`
		State struct {
			Running bool `json:"Running"`
		} `json:"State"`
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
		NetworkSettings struct {
			Networks map[string]struct {
				IPAddress string `json:"IPAddress"`
			} `json:"Networks"`
		} `json:"NetworkSettings"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("environment: decode docker inspect: %w", err)
	}
	nodes := make([]node, 0, len(out))
	for _, c := range out {
		nodes = append(nodes, node{
			ID:      c.ID,
			Name:    strings.TrimPrefix(c.Name, "/"),
			Running: c.State.Running,
			Cluster: c.Config.Labels["io.x-k8s.kind.cluster"],
			Role:    c.Config.Labels["io.x-k8s.kind.role"],
			IP:      c.NetworkSettings.Networks[kindNetwork].IPAddress,
		})
	}
	return nodes, nil
}

// parseIDs splits newline-separated IDs, dropping blanks, sorted.
func parseIDs(raw []byte) []string {
	var ids []string
	for _, f := range strings.Fields(string(raw)) {
		ids = append(ids, f)
	}
	slices.Sort(ids)
	return ids
}

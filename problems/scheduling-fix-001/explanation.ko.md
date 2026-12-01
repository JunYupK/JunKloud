## 개념
Pod가 `Pending`에 머무는 가장 흔한 원인은 스케줄러가 맞는 노드를 찾지 못하는 것입니다. 이유는 Pod의 Events에 `FailedScheduling`으로 남습니다(`kubectl describe pod <pod>`의 Events, 또는 `kubectl get events --sort-by=.lastTimestamp`). 이 문제의 `reports` Deployment에는 두 가지 오류가 겹쳐 있습니다. nodeSelector `kubernetes.io/os: windows`는 어떤 노드에도 맞지 않고, requests(CPU 64, memory 256Gi)는 어떤 노드도 만족시킬 수 없습니다.

스케줄러는 노드마다 필터를 차례로 적용하다가 처음 실패한 필터에서 멈춥니다. 노드 레이블 필터(nodeSelector/affinity)가 리소스 필터보다 먼저이므로, 제공된 상태에서는 `0/1 nodes are available: 1 node(s) didn't match Pod's node affinity/selector.`만 보입니다. nodeSelector만 고치면 다음 이벤트는 `Insufficient cpu`, `Insufficient memory`로 바뀝니다. 그래서 두 오류를 한 번에 알아차리려면 노드의 레이블과 `Allocatable`을 직접 확인해야 합니다.

## 진단 순서
1. `kubectl get pods -n <namespace>`에서 Pod가 `Pending`이고 노드가 배정되지 않은 것(`NODE <none>`)을 봅니다.
2. `kubectl describe pod <pod> -n <namespace>`의 Events에서 `FailedScheduling`과 메시지를 읽습니다. 이 문제는 이 메시지를 `answers/scheduling.txt`에 적게 합니다. 줄 1은 Reason(`FailedScheduling`), 줄 2는 메시지에서 노드가 만족하지 못한 조건을 가리키는 구절(`node affinity/selector`)입니다. 메시지 전체를 줄 2에 붙여 넣어도 됩니다.
3. `kubectl get nodes --show-labels`로 노드 레이블을 확인합니다. `kubernetes.io/os=linux`입니다.
4. `kubectl describe node`의 `Allocatable`과 `Allocated resources`로 노드가 줄 수 있는 CPU와 메모리를 확인합니다.
5. 고친 뒤 `kubectl rollout status deploy/reports`와 `kubectl get pods -o wide`로 확인합니다.

## 해결
`kubectl edit deploy reports -n <namespace>`(또는 `kubectl patch`/`kubectl set resources`)로 Pod 템플릿을 고칩니다.
- `nodeSelector: {kubernetes.io/os: linux}`
- 컨테이너 `app`의 `resources.requests`를 `cpu: 100m`, `memory: 64Mi`로 바꿉니다. `kubectl set resources deploy/reports -c app --requests=cpu=100m,memory=64Mi`로도 됩니다.
Pod 템플릿이 바뀌면 새 ReplicaSet이 롤아웃되고 Pending이던 옛 Pod는 사라집니다. `0.1`, `65536Ki`처럼 같은 양을 다르게 쓴 값도 인정됩니다. Deployment를 지우고 다시 만들어도 됩니다.

## 채점
- `node-selector`, `cpu-request`, `memory-request`: 세 값이 각각 맞아야 합니다. nodeSelector를 지워 버리면 Pod는 뜨지만 이 항목은 얻지 못합니다(문제가 nodeSelector를 요구합니다).
- `ready`, `started`: 앞의 세 항목이 모두 맞아야만 평가합니다. 하나라도 틀리면 "선행 조건 미충족"으로 실패합니다. 요청이 너무 큰 Pod는 `Insufficient cpu/memory` 때문에 Pending이 되는데, 이는 채점 환경이 아니라 학습자 답의 문제이기 때문입니다.
- `event-reason`: `answers/scheduling.txt`에 `FailedScheduling`만 적은 줄이 있어야 합니다.
- `event-cause`: 파일에 `node affinity/selector` 또는 `node selector`가 들어 있어야 합니다. 나중에 보이는 `Insufficient cpu`는 제공된 상태의 이유가 아니므로 점수가 없습니다.
- 줄 끝 공백, 빈 줄, Windows 줄바꿈(CRLF)은 채점에 영향을 주지 않습니다. 실행한 명령어 이력은 보지 않습니다.

## 공식 문서
- [Assigning Pods to Nodes](https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/)
- [Resource Management for Pods and Containers](https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/)
- [Debug Pods](https://kubernetes.io/docs/tasks/debug/debug-application/debug-pods/)
- [Scheduler: Filtering](https://kubernetes.io/docs/concepts/scheduling-eviction/kube-scheduler/#kube-scheduler-implementation)

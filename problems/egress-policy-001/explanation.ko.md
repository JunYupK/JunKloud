## 개념
NetworkPolicy는 **허용 목록**입니다. 어떤 Pod를 `podSelector`가 고르고 `policyTypes`에 `Egress`가 있으면, 그 Pod의 egress는 정책의 `egress` 규칙이 허용한 것만 가능합니다. 규칙이 하나도 없으면 모든 egress가 막힙니다(`podSelector: {}`와 `policyTypes: [Egress]`만 있는 default-deny).
- `podSelector: {}`는 정책이 있는 namespace의 **모든** Pod를 고릅니다. 특정 라벨(`role: app`)만 고르면 다른 Pod는 제한되지 않습니다.
- egress를 막으면 DNS도 막힙니다. 이름으로 Service에 접속하려면 `kube-system`의 DNS로 가는 UDP/TCP 53번 포트를 `to`의 `namespaceSelector`(`kubernetes.io/metadata.name: kube-system`)로 허용합니다.
- `to`에 `podSelector`만 쓰면 정책이 있는 namespace의 Pod만 가리킵니다. `namespaceSelector: {}`를 `podSelector`와 같은 항목에 쓰면 모든 namespace의 그 라벨 Pod가 허용됩니다.
- `ports`가 없는 규칙은 그 목적지로 가는 모든 포트를 허용합니다. `to`가 없는 규칙은 모든 목적지로 가는 그 포트를 허용합니다.
- 한 Pod에 여러 정책이 적용되면 허용은 합집합입니다. 그래서 default-deny, DNS 허용, db 허용을 따로 만들어도 되고 한 정책에 합쳐도 됩니다(`alternative-single-policy`).

## 진단 순서
1. `kubectl get pods --show-labels -n <namespace>`와 `kubectl get svc`로 라벨과 Service 포트를 확인합니다(`role=db`, 8080과 9090).
2. 문제에서 허용할 것(DNS, role=db의 TCP 8080)과 막을 것(그 밖의 모든 것)을 나눕니다.
3. 정책을 적용한 뒤 `kubectl get networkpolicy`와 `kubectl describe networkpolicy`로 각 정책이 고르는 Pod(`PodSelector`)와 허용 규칙을 확인합니다.
4. `kubectl exec deploy/client -- wget -qO- -T 3 http://db:8080`처럼 허용된 길이 열려 있고, `http://cache:8080`은 시간 초과로 막히는지 확인합니다. 막힘은 거부(refused)가 아니라 시간 초과입니다.

## 해결
정책 3개를 `${namespace}`(문제의 namespace)에 만듭니다.
1. `default-deny-egress`: `podSelector: {}`, `policyTypes: [Egress]`, `egress` 없음.
2. `allow-dns`: `podSelector: {}`, `to: [namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: kube-system}}]`, `ports: UDP 53, TCP 53`.
3. `allow-db`: `podSelector: {}`, `to: [podSelector: {matchLabels: {role: db}}]`, `ports: TCP 8080`.

## 채점과 대표 오답
점수는 연결 검사로 계산합니다. 모든 것을 막는 정책은 정답이 아니므로, 막힘을 검사하는 항목(`cache-blocked`, `admin-blocked`, `other-ns-blocked`, `batch-cache-blocked`)은 허용 검사(`db-reachable`, `batch-reachable`)가 통과해야 평가됩니다.
- `db-ready`, `cache-ready`: 제공된 Deployment가 Ready여야 합니다.
- `db-reachable`: `role=app` 클라이언트가 이름으로 db에 접속해 `db-ok`를 받아야 합니다. DNS를 빠뜨리거나 db 허용이 없으면 실패합니다. 모든 egress만 막은 `deny-all`과 DNS만 허용한 `dns-only`는 이 항목과 그 뒤 항목을 모두 잃고 `db-ready`, `cache-ready` 2점만 받습니다.
- `batch-reachable`: `role=batch` 클라이언트도 db에 접속해야 합니다. 허용 정책을 `role=app` Pod에만 적용하면(`allow-app-only`) 이 항목과 `batch-cache-blocked`를 잃습니다.
- `cache-blocked`: `role=app` 클라이언트가 cache에 접속하지 못해야 합니다. 목적지와 상관없이 8080을 허용하면(`anywhere-8080`) 이 항목, `other-ns-blocked`, `batch-cache-blocked`를 잃습니다.
- `admin-blocked`: db의 9090(관리 포트)이 막혀야 합니다. 허용 규칙에 `ports`를 쓰지 않으면(`any-db-port`) 잃습니다.
- `other-ns-blocked`: 다른 namespace의 `role=db` Pod(ext-db)가 막혀야 합니다. `namespaceSelector: {}`와 `podSelector`를 함께 쓰면(`db-any-namespace`) 잃습니다.
- `batch-cache-blocked`: `role=batch` 클라이언트도 cache에 접속하지 못해야 합니다. default-deny의 `podSelector`를 `role=app`으로 좁히면(`app-only`) 잃습니다.
- 정답 변형: DNS와 db 허용을 한 정책에 합친 `alternative-single-policy`, DNS를 `k8s-app: kube-dns` Pod로 좁히고 `matchExpressions`로 role=db를 고른 `alternative-match-expressions`도 만점입니다.

## 공식 문서
- [Network Policies](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
- [Declare Network Policy](https://kubernetes.io/docs/tasks/administer-cluster/declare-network-policy/)

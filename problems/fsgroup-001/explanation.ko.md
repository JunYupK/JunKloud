## 개념
볼륨의 파일과 디렉터리는 소유자와 그룹이 있고, 권한 비트가 `2770`이면 소유자와 그룹만 쓸 수 있고 "그 외 사용자"는 쓸 수 없습니다. 컨테이너 프로세스는 다음 ID로 실행됩니다.
- `runAsUser`: 사용자 ID(uid)
- `runAsGroup`: 기본 그룹 ID(gid). 지정하지 않으면 0(root)
- `fsGroup`(Pod 수준만): 볼륨(emptyDir, PVC 등)의 그룹 소유권을 이 값으로 맞추고, 이 그룹을 프로세스의 **보조 그룹**에 추가합니다. gid는 바뀌지 않습니다.
- `supplementalGroups`: 보조 그룹만 추가하고 볼륨 소유권은 건드리지 않습니다.

이 문제의 `/data`는 그룹 30001만 쓸 수 있습니다. 프로세스가 uid 10001, gid 20001이면 소유자도 아니고 그룹 30001에도 속하지 않아 쓰기가 거부됩니다. `fsGroup: 30001`을 주면 `id`가 `uid=10001 gid=20001 groups=20001,30001`이 되어 쓸 수 있습니다.

## 진단 순서
1. `kubectl logs deploy/ledger-writer -c app`가 `refusing to run as root`이면 아직 root입니다. `runAsUser`/`runAsGroup`을 적습니다.
2. 그 뒤 `write failed`가 나오면 `kubectl exec deploy/ledger-writer -c app -- sh -c 'id; ls -ld /data'`를 실행합니다. `drwxrws--- root 30001`(그룹 30001)과 `groups=20001`을 보면 그룹이 맞지 않는 것을 알 수 있습니다.
3. Pod 수준 `securityContext`에 `fsGroup: 30001`을 추가하고 `kubectl rollout status deploy/ledger-writer`로 끝까지 기다립니다.

## 해결
```
kubectl patch deploy ledger-writer --type=merge -p '{"spec":{"template":{"spec":{"securityContext":{"runAsUser":10001,"runAsGroup":20001,"fsGroup":30001}}}}}'
```
`runAsUser`와 `runAsGroup`을 `app` 컨테이너의 `securityContext`에 적어도 정답입니다(`alternative-container-level`). `fsGroup`은 Pod 수준에만 쓸 수 있습니다.

## 채점과 대표 오답
- `ready`: replica 1개가 10초 동안 Ready여야 합니다. 앱이 쓰기 실패를 로그로만 남기므로 쓰기가 막혀도 Pod는 Ready입니다. root로 실행해도 Ready입니다.
- `run-as-user`, `run-as-group`, `fs-group`: 선언된 값이 10001, 20001, 30001이어야 합니다.
- `process-uid`, `process-gid`: 실행 중인 컨테이너에서 `id -u`, `id -g`를 읽어 확인합니다. `runAsGroup`을 빼면(`no-run-as-group`) gid가 0이 되어 실패하지만 `fsGroup` 덕분에 쓰기는 성공합니다.
- `volume-write`: 로그에 `write ok`가 있어야 합니다. `fsGroup`을 빼면(`no-fsgroup`) 쓰기가 거부됩니다. `fsGroup`을 gid와 같은 20001로 적는 실수(`wrong-fsgroup`)도 볼륨 그룹(30001)과 맞지 않아 실패합니다. `supplementalGroups: [30001]`(`supplemental-instead`)은 쓰기는 되지만 문제가 요구한 `fsGroup`이 아니므로 `fs-group` 항목을 잃습니다. `fsGroup`만 적고 사용자를 바꾸지 않으면(`root-with-fsgroup`) 앱이 root 실행을 거부합니다.

## 공식 문서
- [Configure a Security Context for a Pod or Container](https://kubernetes.io/docs/tasks/configure-pod-container/security-context/)
- [Set the security context for a Pod: fsGroup](https://kubernetes.io/docs/tasks/configure-pod-container/security-context/#set-the-security-context-for-a-pod)

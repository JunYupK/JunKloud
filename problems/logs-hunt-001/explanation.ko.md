## 개념
컨테이너 로그는 컨테이너마다 따로 쌓입니다. Pod에 컨테이너가 둘 이상이면 `kubectl logs <pod>`는 첫 컨테이너(여기서는 모두 `api`)의 로그만 보여 주고 `Defaulted container "api" out of: api, reconciler` 같은 안내를 stderr에 남깁니다. 이 문제의 오류 줄은 두 번째 컨테이너의 로그에만 있으므로, 기본 컨테이너만 보면 어느 Pod에서도 찾을 수 없습니다. 또 비슷한 줄(`label write failed`, `ledger write slow`)이 다른 Pod에 있어서 `write failed`만 검색하면 엉뚱한 Pod가 걸립니다.

## 진단 순서
1. `kubectl get pods -n <namespace>`로 Pod 네 개를 확인하고, `kubectl get pod <pod> -o jsonpath='{.spec.containers[*].name}'`처럼 컨테이너 이름을 확인합니다.
2. 모든 Pod의 모든 컨테이너 로그를 한 번에 훑습니다. 예: `for p in catalog payments shipping gateway; do kubectl logs $p --all-containers --prefix -n <namespace>; done | grep "ledger write failed"`. `--prefix`는 줄 앞에 `[pod/payments/reconciler]`처럼 Pod와 컨테이너 이름을 붙여 줍니다. `--prefix`가 없으면 줄만 나오고 어느 컨테이너인지 알 수 없습니다.
3. 찾은 줄에서 Pod 이름, 컨테이너 이름, `trace=` 값을 읽어 `answers/hunt.txt`에 적습니다.

## 해결
`answers/hunt.txt`에 다음 세 줄을 적습니다.
```
pod=payments
container=reconciler
trace=7f3c91
```
줄 순서와 `=` 앞뒤 공백, 줄 끝 공백, Windows 줄바꿈(CRLF)은 채점에 영향을 주지 않습니다.

## 채점
- `pod`: `pod=payments` 줄이 있어야 합니다. `shipping`은 `label write failed`를 찍는 비슷한 줄일 뿐입니다.
- `container`: `container=reconciler` 줄이 있어야 합니다. 기본 컨테이너 `api`로 적으면 점수를 얻지 못합니다.
- `trace`: `trace=7f3c91` 줄이 있어야 합니다. 다른 Pod의 trace 값(`91d0aa`, `2b8e44`)은 오답입니다.
- 세 항목은 서로 독립이라 하나가 틀려도 나머지는 따로 채점됩니다. 실행한 명령어 이력은 채점하지 않고 답 파일의 내용만 확인합니다.

## 공식 문서
- [kubectl logs](https://kubernetes.io/docs/reference/kubectl/generated/kubectl_logs/)
- [Logging Architecture](https://kubernetes.io/docs/concepts/cluster-administration/logging/)
- [Debug Running Pods](https://kubernetes.io/docs/tasks/debug/debug-application/debug-running-pod/)

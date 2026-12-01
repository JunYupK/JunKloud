## 개념
기본적으로 모든 Pod에는 ServiceAccount 토큰이 `/var/run/secrets/kubernetes.io/serviceaccount/token`에 마운트됩니다. API 서버를 호출할 필요가 없는 Pod에는 이 토큰이 불필요한 공격 면이 됩니다. `automountServiceAccountToken: false`로 마운트를 끌 수 있고, 설정 위치는 두 곳입니다.
- ServiceAccount: 그 ServiceAccount를 쓰는 모든 Pod의 기본값이 됩니다.
- Pod의 `spec.automountServiceAccountToken`: ServiceAccount의 설정보다 **우선**합니다. ServiceAccount가 `false`여도 Pod가 `true`로 적으면 토큰이 마운트됩니다.

## 진단 순서
1. `kubectl get sa metrics-agent -o yaml`로 `automountServiceAccountToken: false`가 들어갔는지 확인합니다.
2. `kubectl get pod agent -o jsonpath='{.spec.serviceAccountName}'`으로 Pod가 그 ServiceAccount를 쓰는지 확인합니다. 지정하지 않으면 `default`입니다.
3. `kubectl logs agent`가 `token=absent`인지, `kubectl exec agent -- ls /var/run/secrets/kubernetes.io/serviceaccount`가 "No such file"인지 확인합니다.

## 해결
```
kubectl create serviceaccount metrics-agent --dry-run=client -o yaml
```
결과 맨 위 수준에 `automountServiceAccountToken: false`를 추가해 적용하고, Pod YAML의 `spec`에 `serviceAccountName: metrics-agent`를 적습니다. Pod의 `automountServiceAccountToken`은 적지 않아도 됩니다. `false`로 적어도 정답이고(`alternative-both-opt-out`), `true`로 적으면 토큰이 마운트됩니다.

## 채점과 대표 오답
- `service-account`: ServiceAccount의 `automountServiceAccountToken`이 `false`여야 합니다. 필드를 빼면(기본값 true) 이 항목과 `no-token`을 잃습니다.
- `pod-account`: Pod가 `metrics-agent`로 실행되어야 합니다. `serviceAccountName`을 빼면 default ServiceAccount를 쓰고 토큰이 마운트됩니다.
- `ready`: Pod가 10초 동안 Ready여야 합니다.
- `no-token`: 로그에 `token=absent`가 있어야 합니다. Pod에서 `automountServiceAccountToken: true`로 덮어쓰면 실패합니다. Pod에만 `false`를 적고 default ServiceAccount를 쓰면 로그는 통과하지만 `pod-account`를 잃습니다.

## 공식 문서
- [Configure Service Accounts for Pods](https://kubernetes.io/docs/tasks/configure-pod-container/configure-service-account/)
- [Managing Service Accounts](https://kubernetes.io/docs/reference/access-authn-authz/service-accounts-admin/)

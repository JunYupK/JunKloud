## 개념
`kubectl logs`는 리소스 `pods`가 아니라 **하위 리소스 `pods/log`**의 `get` 권한을 씁니다. 마찬가지로 `kubectl exec`는 `pods/exec`의 `create`(와 `get`)가 필요합니다. RBAC에서 `pods`를 허용해도 `pods/log`는 따로 적어야 허용됩니다. 반대로 `*`는 `pods/exec`를 포함한 모든 하위 리소스까지 허용하므로 최소 권한 문제에서는 피합니다.

권한은 두 곳에서 올 수 있습니다.
- RoleBinding이 Role(또는 ClusterRole)을 한 네임스페이스에만 연결합니다.
- ClusterRoleBinding은 ClusterRole을 **모든 네임스페이스**에 연결합니다. 한 네임스페이스 안의 Role만 고쳐서는 이 경로를 막을 수 없습니다.

## 진단 순서
1. `kubectl auth can-i --list --as=system:serviceaccount:<네임스페이스>:log-viewer -n <네임스페이스>`로 지금 가진 권한을 봅니다. 하위 리소스 하나는 `kubectl auth can-i get pods --subresource=log --as=...`로 묻습니다.
2. `kubectl get rolebinding,role -n <네임스페이스>`와 `kubectl get clusterrolebinding -o wide | grep log-viewer`로 권한이 어디에서 오는지 찾습니다.
3. 고친 뒤 같은 `can-i` 질문을 다시 합니다. kube-system에는 `-n kube-system`을, 모든 네임스페이스에는 `-A`를 붙여 묻습니다.

## 해결
Role `pod-access`의 규칙을 `pods`의 `get`과 `pods/log`의 `get`만 남기고 고칩니다.
```
rules:
- apiGroups: [""]
  resources: ["pods"]
  verbs: ["get"]
- apiGroups: [""]
  resources: ["pods/log"]
  verbs: ["get"]
```
그리고 모든 네임스페이스에 권한을 주는 ClusterRoleBinding `jk-pod-lister`를 지웁니다(`kubectl delete clusterrolebinding jk-pod-lister`). Role과 RoleBinding을 둘로 나눠도 같은 권한이면 정답입니다(`alternative-split-roles`).

## 채점과 대표 오답
- `get-pods`, `get-logs`: 두 권한이 모두 있어야 합니다. `pods/log`를 빼면 `kubectl logs`가 `Forbidden`입니다.
- `no-list-watch`, `no-delete`: 처음 Role의 list/watch/delete와 ClusterRole의 list를 없애야 합니다. `pods/log`만 추가하고 나머지를 두면(`logs-added-only`) 이 항목들과 `one-namespace`를 잃습니다.
- `no-exec`: `pods/exec`를 함께 적거나(`exec-added`) `*`(`all-resources`)를 쓰면 `pods/exec`가 열립니다.
- `one-namespace`: ClusterRoleBinding이 남아 있으면(`cluster-binding-kept`) kube-system과 모든 네임스페이스에서도 Pod를 읽을 수 있어 실패합니다.
- `nothing-else`: `*` 규칙은 secrets 등 다른 리소스까지 열어 줍니다.
- `default-sa`: RoleBinding의 subject를 `default`로 잘못 바꾸면(`bound-to-default`) log-viewer는 권한을 잃고 default가 권한을 얻습니다.

## 공식 문서
- [Using RBAC Authorization](https://kubernetes.io/docs/reference/access-authn-authz/rbac/)
- [Referring to resources: subresources](https://kubernetes.io/docs/reference/access-authn-authz/rbac/#referring-to-resources)
- [kubectl auth can-i](https://kubernetes.io/docs/reference/kubectl/generated/kubectl_auth/kubectl_auth_can-i/)

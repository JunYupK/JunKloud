## 개념
ConfigMap과 Secret은 환경 변수 말고 **볼륨**으로도 쓸 수 있습니다. 볼륨으로 마운트하면 키 하나가 파일 하나가 되고, 값은 파일 내용입니다.
- `items`: 노출할 키와 파일 이름(`path`)을 고릅니다. `items`를 쓰면 적은 키만 파일이 되고 나머지 키(여기서는 `internal`)는 마운트되지 않습니다. `items`가 없으면 모든 키가 키 이름 그대로 파일이 됩니다.
- `defaultMode`: 볼륨의 모든 파일 권한입니다. ConfigMap과 Secret 볼륨의 기본값은 `0644`(10진수 420)입니다. Secret 파일을 소유자만 읽게 하려면 `defaultMode: 0400`을 씁니다. YAML에서 `0400`은 8진수이며 JSON/API에서는 256입니다. 키별로 `items[].mode`를 줄 수도 있습니다.
- 볼륨 파일은 심볼릭 링크입니다. `stat -L`로 링크가 가리키는 실제 파일의 권한을 읽습니다.

## 진단 순서
1. `kubectl get cm site-config -o yaml`로 ConfigMap의 키를 확인하고, `kubectl describe secret site-secret`로 Secret의 키 이름을 확인합니다(describe는 값을 보여 주지 않습니다).
2. Pod 뼈대는 `kubectl run site --image=docker.io/library/busybox:1.37.0 --dry-run=client -o yaml`로 만들고 `command`, `volumes`, `volumeMounts`를 적습니다. `imagePullPolicy: Never`를 잊지 마세요.
3. `kubectl logs site`가 세 줄과 `secret-mode=400`을 보여 주는지 확인합니다. `kubectl exec site -- ls /etc/site`는 파일 이름을 보여 줍니다.
4. Pod가 `ContainerCreating`에서 멈추면 `kubectl describe pod site`의 Events에서 `MountVolume.SetUp failed ... not found`(이름이나 키 오타)를 찾습니다.

## 해결
볼륨 `config`는 `configMap: {name: site-config, items: [{key: greeting, path: greeting.txt}, {key: motd, path: motd.txt}]}`, 볼륨 `creds`는 `secret: {secretName: site-secret, defaultMode: 0400}`으로 만들고 각각 `/etc/site`, `/etc/site-secret`에 마운트합니다.

## 채점과 대표 오답
- `config-volume`: ConfigMap 이름, 두 `items` 경로가 맞고 `internal`이 `items`에 없어야 합니다. `items`를 빼면(`all-keys-mounted`) 파일 이름이 키 이름이 되어 `cat`이 실패하고, 이 항목이 통과하지 않으면 `ready`와 로그 항목이 선행 조건 미충족으로 실패합니다.
- `secret-volume`: `secretName`이 `site-secret`이어야 합니다. 이름이 틀리면 Pod가 시작하지 못합니다(`secret-value-as-name`처럼 이름 자리에 Secret 값을 넣은 경우도 같습니다. 채점 결과는 값을 가려서 `[REDACTED]`로 보여 줍니다).
- `ready`: Pod가 10초 동안 Ready여야 합니다.
- `config-output`: 로그에 세 줄이 있어야 하고 `not-for-the-pod`는 없어야 합니다. 마운트 경로를 `/etc/site`가 아닌 곳에 두면(`wrong-mount-path`) 실패합니다.
- `secret-mode`: `secret-mode=400`이 있어야 합니다. `defaultMode`를 빼면(`default-secret-mode`) 644가 찍힙니다. `items[].mode: 0400`(`alternative-item-mode`)과 `readOnly: true` 마운트(`alternative-readonly-mounts`)도 정답입니다.
- `secret-unchanged`: Secret 값이 처음 그대로여야 합니다. 지우고 새 값으로 만들면(`secret-recreated`) 이 항목을 잃습니다.

## 공식 문서
- [Configure a Pod to Use a ConfigMap](https://kubernetes.io/docs/tasks/configure-pod-container/configure-pod-configmap/)
- [Secrets: using Secrets as files from a Pod](https://kubernetes.io/docs/concepts/configuration/secret/#using-secrets-as-files-from-a-pod)

컨테이너의 `command`는 이미지의 ENTRYPOINT를, `args`는 CMD를 덮어씁니다. `["echo", "$GREETING"]`처럼 셸 없이 실행하면 `$GREETING`이 확장되지 않고 글자 그대로 출력됩니다. 환경 변수를 확장하려면 `command: ["sh", "-c"]`로 셸을 띄우고 스크립트를 `args`에 한 덩어리로 넣습니다. 스크립트 안에서는 큰따옴표(`"$GREETING"`)여야 변수가 확장되고, 작은따옴표는 글자 그대로 출력합니다.

`kubectl edit deployment greeter`(또는 `kubectl get deployment greeter -o yaml`로 내려받아 고친 뒤 `kubectl apply -f`)로 Pod 템플릿의 `env`, `command`, `args`를 고치면 새 ReplicaSet이 롤아웃됩니다. (Pod 자체의 `command`는 수정할 수 없으므로 Pod를 직접 고치지 않습니다.) 컨테이너가 계속 살아 있어야 Ready가 되므로 `while true; do ...; sleep 2; done` 반복문이 필요합니다. `echo`와 `printf` 모두 정답이며, 한 줄 전체가 `Hello, CKAD!`, `release=v2`와 일치해야 합니다.

공식 문서: https://kubernetes.io/docs/tasks/inject-data-application/define-command-argument-container/

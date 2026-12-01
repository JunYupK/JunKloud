네이티브 사이드카는 `initContainers`에 넣고 `restartPolicy: Always`를 준 컨테이너입니다. 일반 init 컨테이너와 달리 종료를 기다리지 않고 시작에 성공하면 다음 컨테이너가 시작되며, Pod가 끝날 때까지 계속 실행되고 재시작됩니다. 따라서 로그 수집기처럼 앱보다 먼저 떠서 앱과 함께 살아 있어야 하는 보조 프로세스에 맞습니다. 일반 `containers`에 사이드카를 넣으면 시작 순서가 보장되지 않고, `restartPolicy`를 빼먹은 init 컨테이너는 끝나지 않아 앱이 시작되지 않습니다.

두 컨테이너는 `emptyDir` 볼륨 `logs`로 파일을 공유합니다. 사이드카는 `tail -F`로 아직 없는 `app.log`를 기다렸다가 따라 읽고, 각 줄에 `shipped: `를 붙여 `shipped.log`에 덧붙입니다. 앱은 `event <n>`을 `app.log`에 쓰고, `shipped.log`의 마지막 줄을 출력해 사이드카가 실제로 동작함을 로그로 보입니다. 사이드카의 마운트 경로는 앱과 달라도 같은 볼륨이면 정답입니다.

진단 순서: `kubectl get pod collector`의 `Init:` 상태, `kubectl describe pod collector`의 Init Containers 항목, `kubectl logs collector -c app`, `kubectl exec collector -c app -- ls /var/log/app`.

공식 문서: https://kubernetes.io/docs/concepts/workloads/pods/sidecar-containers/

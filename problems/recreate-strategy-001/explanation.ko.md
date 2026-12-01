Recreate 전략은 새 Pod를 만들기 전에 옛 Pod를 모두 지웁니다. 두 버전이 동시에 떠서는 안 되는 앱에 씁니다. 전략을 RollingUpdate에서 Recreate로 바꿀 때 `spec.strategy.rollingUpdate`(maxSurge/maxUnavailable)가 남아 있으면 API 서버가 `may not be specified when strategy type is Recreate`로 거부하므로, `kubectl edit`에서 type을 바꾸면서 `rollingUpdate:` 블록도 지웁니다. `kubectl patch deploy pulse --type=merge -p '{"spec":{"strategy":{"type":"Recreate","rollingUpdate":null}}}'`처럼 null로 지울 수도 있습니다.

풀이: `kubectl set env deploy/pulse APP_VERSION=v2`, `kubectl scale deploy/pulse --replicas=3`, `kubectl annotate deploy/pulse kubernetes.io/change-cause="release v2 with Recreate"`, 전략과 `revisionHistoryLimit: 3`은 `kubectl edit`로 고칩니다. `kubectl rollout status deploy/pulse`로 끝까지 확인하고 `kubectl rollout history deploy/pulse`에서 CHANGE-CAUSE 열을 봅니다. change-cause는 Deployment 자신의 metadata annotation이며 Pod template의 annotation이 아닙니다(Pod template에 넣으면 새 revision만 늘어납니다).

대표 오답: 전략을 안 바꿈(RollingUpdate), change-cause 누락, 3개로 늘리지 않음(Ready 검사의 replica 수가 맞지 않아 ready와 로그도 실패), APP_VERSION을 그대로 둠, `revisionHistoryLimit` 기본값 10. `echo`와 `printf` 등 동등한 출력 명령은 허용됩니다.

공식 문서: https://kubernetes.io/docs/concepts/workloads/controllers/deployment/#recreate-deployment , https://kubernetes.io/docs/concepts/workloads/controllers/deployment/#checking-rollout-history-of-a-deployment

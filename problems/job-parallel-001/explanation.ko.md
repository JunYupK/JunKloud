Job은 `completions`만큼 Pod를 성공시키고, `parallelism`만큼 동시에 실행합니다. `kubectl create job shred-batch --image=... -- sh -c "echo shredded"`로 뼈대를 만들고 `--dry-run=client -o yaml`로 받은 YAML에 `completions: 6`, `parallelism: 2`, `backoffLimit: 2`를 추가하고, 컨테이너 이름이 `shred-batch`로 만들어지므로 `worker`로 바꿔 적용합니다. `backoffLimit`의 기본값은 6이므로 직접 지정하지 않으면 정답이 아닙니다.

진단 순서: `kubectl get job shred-batch`의 COMPLETIONS가 6/6이 되는지, `kubectl get pods`로 동시에 2개씩 실행되는지, `kubectl logs job/shred-batch`로 출력을 확인합니다. 대표 오답은 `parallelism: 1`(순차 실행), `completions: 1`(Pod 1개만 성공), `backoffLimit` 누락(기본 6), 다른 출력, 명령 실패(`BackoffLimitExceeded`)입니다. `restartPolicy`는 `Never`와 `OnFailure` 모두 정답입니다.

공식 문서: https://kubernetes.io/docs/concepts/workloads/controllers/job/

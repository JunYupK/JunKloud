Helm release는 upgrade마다 revision이 하나씩 쌓입니다. `helm history ledger`로 revision 목록과 상태를 보고, `helm get values ledger --revision 1`과 `--revision 2`를 비교하면 upgrade에서 바뀐 값(`keepalive: forever`)을 찾을 수 있습니다. 같은 값을 `kubectl describe pod`와 `kubectl logs`의 원인(`sleep: invalid number 'forever'`)과 대조해 확인합니다.

풀이: `helm rollback ledger 1`로 revision 1의 chart와 values를 새 revision 3으로 되돌립니다. `helm upgrade ledger chart --set keepalive=1h`처럼 정상 값으로 다시 upgrade해도 같은 결과(revision 3, effective values 정상)이므로 대안 정답입니다. 파일에는 `good_revision=1`과 `bad_key=keepalive`를 적습니다(`mode`는 바뀌지 않았습니다).

대표 오답: `kubectl edit deployment`로 live 값만 고치면 Pod는 Ready가 되지만 release는 여전히 revision 2이고 values도 그대로여서 release 점수 두 개를 잃습니다(다음 helm 명령이 되돌립니다). `helm uninstall` 후 다시 설치하면 revision이 1로 돌아가 history가 이어지지 않습니다. 파일의 revision이나 키가 틀리면 해당 줄의 점수가 없습니다.

참고: 이 문제의 release 기록은 setup이 만든 Secret(`sh.helm.release.v1.ledger.v1`, `.v2`)입니다. Helm은 기록을 namespace의 Secret으로 저장하므로 `helm list`, `history`, `rollback`이 실제와 같이 동작합니다.

공식 문서: https://helm.sh/docs/helm/helm_rollback/ , https://helm.sh/docs/helm/helm_history/

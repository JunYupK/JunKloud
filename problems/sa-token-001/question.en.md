In namespace `${namespace}`, create a ServiceAccount named `metrics-agent` that does not mount an API token automatically (`automountServiceAccountToken: false`). Then create Pod `agent` that runs as that ServiceAccount (`serviceAccountName`). The Pod has one container named `app` from the pinned provided busybox image, and runs `sh -c` with this script:

```
if [ -e /var/run/secrets/kubernetes.io/serviceaccount/token ]; then echo token=mounted; else echo token=absent; fi; exec sleep 3600
```

The Pod must print `token=absent`, so no ServiceAccount token may be mounted in it. Only a notes ConfigMap exists initially (0 points).

Each requirement is worth 1 point: ServiceAccount `metrics-agent` has `automountServiceAccountToken: false`; Pod `agent` has `serviceAccountName: metrics-agent`; Pod `agent` is Ready (10-second stability window, 60-second limit); the `app` log has the line `token=absent` (30-second limit, after Ready).

Deployment `pulse` in `${namespace}` runs container `app` from the pinned provided busybox image, prints `version=v1` from the environment variable `APP_VERSION`, uses the `RollingUpdate` strategy and has 1 replica. Release version v2 by changing this existing Deployment:

- use the `Recreate` strategy (the API server rejects `Recreate` while a `rollingUpdate` block is still set);
- set `APP_VERSION=v2` on container `app`;
- add the annotation `kubernetes.io/change-cause: release v2 with Recreate` to the Deployment's own metadata;
- scale to 3 replicas;
- limit the revision history to 3 old ReplicaSets (`revisionHistoryLimit: 3`).

The rollout must complete with 3 updated replicas, all Ready without restart for 10 seconds (60-second limit), and no Pod of the old revision left. Every `app` Pod must print the line `version=v2`.

Each requirement is worth 1 point: the Deployment exists; strategy `Recreate`; 3 replicas; `APP_VERSION=v2`; the change-cause annotation; `revisionHistoryLimit: 3`; stable readiness of the current revision; the log line. The initial Deployment earns 1/8.

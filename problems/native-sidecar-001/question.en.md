In namespace `${namespace}`, create Pod `collector` with a regular container `app` and a native sidecar `log-tail`. Both use the pinned provided busybox image. `log-tail` is an init container that keeps running (`restartPolicy: Always`). Only a notes ConfigMap exists initially (0 points).

- An emptyDir volume named `logs` is mounted at `/var/log/app` in `app`, and also mounted in `log-tail` (any path).
- About every second, `app` appends a line `event <n>` (n = 1, 2, 3, ...) to `app.log` in that volume and prints the same line; then, if `shipped.log` exists in the volume, `app` prints its last line.
- `log-tail` follows `app.log` (it starts before the file exists) and appends every new line, prefixed with `shipped: `, to `shipped.log` in the same volume.

Each requirement is worth 1 point: the Pod exists; `log-tail` is declared under `initContainers` with `restartPolicy: Always`; the `logs` volume is shared as described; `log-tail` is running and Ready (30-second limit); the whole Pod is stably Ready (5-second window, 90-second limit); the `app` log has complete `event <n>` lines; the `app` log has complete `shipped: event <n>` lines (45 seconds each, after Ready). Without the `restartPolicy: Always` declaration, the sidecar, Ready and log points are not awarded.

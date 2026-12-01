Deployment `ledger-writer` in `${namespace}` runs one Pod. Its init container `prepare` runs as root and gives the `emptyDir` volume `data` (mounted at `/data` in both containers) the group `30001` with mode `2770`, so only the owner and that group can write there. Container `app` refuses to run as root. As a non-root user it writes `/data/heartbeat` every 3 seconds and logs `write ok`, or `write failed` when the write is denied. Today the Pod runs as root, so `app` logs `refusing to run as root`.

Change Deployment `ledger-writer` so that:

- container `app` runs as user ID `10001` (`runAsUser`) and group ID `20001` (`runAsGroup`);
- the Pod's `fsGroup` is the group ID that owns `/data` (`30001`), so that this user can write to the volume.

Then `app` must log `write ok`.

Each requirement is worth 1 point: Deployment `ledger-writer` has 1 Ready replica (10-second stability window, 90-second limit); the effective `runAsUser` of `app` is `10001`; the effective `runAsGroup` of `app` is `20001`; the Pod-level `fsGroup` is `30001`; a running Pod really runs `app` as uid `10001` (read with `id -u`) and as gid `20001` (read with `id -g`), one point each, and both need the Ready point because the grade examines a running Pod; the `app` log has the line `write ok` (30-second limit, after Ready).

Helm release `ledger` in `${namespace}` was upgraded with a bad value, and its Deployment `ledger-web` no longer becomes Ready. The release's chart is the local `chart/` (`ledger-chart` 0.1.0); revision 1 worked. Use Helm to restore the release to its last working revision. Do not uninstall the release: it must stay `deployed` as release `ledger` of chart `ledger-chart` 0.1.0, with its history continued, so its latest revision is 3 or higher.

After the fix, the release's effective values must be `mode: stable` and `keepalive: 1h`. Deployment `ledger-web` must run container `web` with `MODE=stable` and `KEEPALIVE=1h`, finish its current rollout with 2 replicas and stay Ready without restart for 10 seconds (60-second limit). Every `web` Pod must print the line `mode=stable keepalive=1h`.

Also write two lines to `notes.txt` in your workspace: `good_revision=<number>` for the last working revision, and `bad_key=<name>` for the values key whose bad value broke the release.

Each requirement is worth 1 point: release status, chart and revision; effective values; live Deployment values; stable readiness; the log line; the `good_revision` line; the `bad_key` line. Release objects are not checked, only the release record and the live Deployment. Only the release and the broken Deployment exist initially (0/7).

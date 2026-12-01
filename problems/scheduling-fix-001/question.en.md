Deployment `reports` in `${namespace}` runs 2 replicas of container `app` from the pinned provided busybox image, but its Pods stay Pending.

The scheduler records why in a `FailedScheduling` event for the Pods as provided (`kubectl describe pod` or `kubectl get events`; events are kept for about an hour, so you can still read it after your fix). Write that reason to `answers/scheduling.txt` in your workspace, on two lines: line 1 is the event's Reason (one word); line 2 is the part of the event message that names the Pod constraint no node satisfied (copy the phrase from the message).

Then fix Deployment `reports` so that its Pods are scheduled:

- set a `nodeSelector` on the label `kubernetes.io/os`, with the value the node really has (see `kubectl get nodes --show-labels`);
- set the requests of container `app` to `100m` CPU and `64Mi` memory.

Both replicas must be Ready for 10 seconds (90-second limit), and the log of container `app` must contain the line `report-runner started` (30-second limit). These two points are earned only when the `nodeSelector` and both requests are right.

Each requirement is worth 1 point: the `nodeSelector`; the CPU request; the memory request; 2 Ready replicas; the log line; line 1 of the answer file; line 2 of the answer file.

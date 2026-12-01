Deployment `greeter` in `${namespace}` has a Pod that keeps crashing: its command prints the variable names instead of their values and then exits. Fix the Deployment. Its container `app` uses the pinned provided busybox image and must have:

- environment variables `GREETING=Hello`, `TARGET=CKAD` and `RELEASE=v2`;
- `command` is exactly `["sh", "-c"]`, with the script passed in `args`;
- a loop that runs forever and prints the two complete log lines `Hello, CKAD!` and `release=v2`, for example every 2 seconds (printing them from the variables is the intended way; only the log lines are graded);
- a Pod that stays running, so the Deployment becomes Ready.

Each requirement is worth 1 point: the environment variables; `command` and `args`; a stable Ready Deployment (3-second window, 60-second limit); the line `Hello, CKAD!`; the line `release=v2` (30 seconds each, after Ready).

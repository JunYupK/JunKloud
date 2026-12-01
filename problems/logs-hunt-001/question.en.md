Four Pods run in `${namespace}`: `catalog`, `payments`, `shipping` and `gateway`. Each Pod has two containers. Exactly one container of one Pod has logged a line that contains `ledger write failed`.

Find that line and write three lines to `answers/hunt.txt` in your workspace:

- `pod=<Pod name>`: the Pod that logged the line;
- `container=<container name>`: the container of that Pod that logged it;
- `trace=<value>`: the value after `trace=` on that same log line.

Other containers log similar-looking lines; only a line that contains `ledger write failed` counts.

Each requirement is worth 1 point: the Pod name; the container name; the trace value.

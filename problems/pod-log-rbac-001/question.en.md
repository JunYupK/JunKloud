ServiceAccount `log-viewer` exists in `${namespace}`. Today its access comes from Role `pod-access` and RoleBinding `pod-access` in `${namespace}`, and also from a ClusterRoleBinding. It is too wide and it lacks the one thing `kubectl logs` needs. Change the access so that `log-viewer` can read Pod logs in `${namespace}` and nothing more:

- Allowed in `${namespace}`: `get` on `pods`, and `get` on `pods/log` (the subresource behind `kubectl logs`).
- Denied in `${namespace}`: `list` and `watch` on `pods`; `delete` and `deletecollection` on `pods`; `create` and `get` on `pods/exec`.
- Denied elsewhere: `get` on `pods` and on `pods/log` in the namespace `kube-system`, and `get` on `pods` across all namespaces.
- Denied anything else in `${namespace}`, for example `get` on `secrets`, `configmaps` and `services`.
- The `default` ServiceAccount of `${namespace}` must stay without `get` on `pods` and on `pods/log`.

Any layout of Roles and RoleBindings that gives exactly these rights earns the points. A cluster-scoped object that you create, such as a ClusterRole or a ClusterRoleBinding, is not removed when the problem is reset, so give new rights with a Role and a RoleBinding in `${namespace}`.

Each requirement is worth 1 point and is checked by asking the cluster what the ServiceAccount is allowed: `get` on `pods` is allowed; `get` on `pods/log` is allowed; `list` and `watch` on `pods` are denied; `delete` and `deletecollection` on `pods` are denied; `create` and `get` on `pods/exec` are denied; the `kube-system` and all-namespaces requests are denied; the `secrets`, `configmaps` and `services` requests are denied; the `default` ServiceAccount is denied `get` on `pods` and on `pods/log`.

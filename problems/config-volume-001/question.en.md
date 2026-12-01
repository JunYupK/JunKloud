ConfigMap `site-config` (keys `greeting`, `motd` and `internal`) and Secret `site-secret` (key `password`) already exist in `${namespace}`. Create Pod `site` with one container named `web` from the pinned provided busybox image. It runs `sh -c` with this script:

```
cat /etc/site/greeting.txt; cat /etc/site/motd.txt; printf 'secret-mode=%s\n' "$(stat -L -c %a /etc/site-secret/password)"; exec sleep 3600
```

Mount the data as files:

- A volume named `config` from ConfigMap `site-config`, mounted at `/etc/site`. Use `items` so that it holds exactly two files: key `greeting` as `greeting.txt` and key `motd` as `motd.txt`. Key `internal` is not one of them.
- A volume named `creds` from Secret `site-secret`, mounted at `/etc/site-secret`. The file `password` in it must have mode `0400` (for example `defaultMode: 0400`; `stat` prints it as `400`).

Secret `site-secret` must still hold the `password` value it had; the grade never shows it.

Each requirement is worth 1 point: volume `config` reads ConfigMap `site-config` through `items` for `greeting` and `motd` only; volume `creds` reads Secret `site-secret`; Pod `site` is Ready (10-second stability window, 60-second limit; this point needs the first two, because a volume that cannot be mounted keeps the Pod from starting); the `web` log has the lines `welcome=to the site`, `currency=EUR` and `closed on sundays` and nothing of key `internal`; the `web` log has the line `secret-mode=400`; Secret `site-secret` still holds its value (30-second limit for each log point, after Ready).

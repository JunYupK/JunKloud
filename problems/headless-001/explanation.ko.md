## 개념
StatefulSet의 Pod는 이름이 고정(`web-0`, `web-1`)이고, 이 이름을 DNS로 찾으려면 **headless Service**가 필요합니다. headless Service는 `clusterIP: None`인 Service입니다. 가상 IP를 만들지 않고, DNS가 Service 이름 하나에 Pod IP 전체를 돌려주며, Pod마다 `<pod>.<service>.<namespace>.svc.cluster.local` 이름(여기서는 짧게 `web-0.web`)을 만들어 줍니다.
- StatefulSet의 `spec.serviceName`은 이 Service의 이름입니다. Pod의 DNS 이름은 `serviceName`과 같은 이름의 headless Service가 있을 때만 생깁니다. 이름이 다르면 `web-0.web`은 풀리지 않습니다.
- 일반 ClusterIP Service는 Pod마다의 DNS 이름을 만들지 않습니다(`cluster-ip`). `clusterIP`는 만든 뒤에 바꿀 수 없으므로 틀렸다면 지우고 다시 만듭니다.
- Pod DNS 이름은 Service의 `selector`가 Pod와 맞아 endpoint가 생겼을 때만 만들어집니다.

## 진단 순서
1. `kubectl get statefulset web -o jsonpath='{.spec.serviceName}'`으로 `serviceName`을 확인합니다(`web`).
2. `kubectl get svc`로 `web` Service가 있는지, `CLUSTER-IP`가 `None`인지 확인합니다.
3. `kubectl get pods --show-labels`로 Pod의 라벨(`app=web`)을 확인하고, `kubectl get endpointslice`로 Service의 endpoint가 Pod 둘로 채워졌는지 확인합니다. 비어 있으면 selector가 틀린 것입니다.
4. `kubectl logs deploy/reader`가 두 Pod에 대해 `answered` 줄을 찍는지 확인합니다. 또는 `kubectl exec`로 `nslookup web-0.web`을 실행해 봅니다.

## 해결
```
kubectl create service clusterip web --clusterip=None --tcp=8080:8080 --dry-run=client -o yaml
```
결과의 `selector`를 `app: web`으로 고치고(`kubectl create service`는 `app: web`을 기본 selector로 씁니다), 포트 이름을 `http`로 적은 뒤 적용합니다. 최종 모양은 `spec: {clusterIP: None, selector: {app: web}, ports: [{name: http, port: 8080, targetPort: 8080}]}`입니다. `reader`는 2초마다 다시 요청하므로 Service를 만든 뒤 몇십 초 안에 두 줄이 나타납니다(DNS가 이전의 실패 응답을 잠시 기억합니다).

## 채점과 대표 오답
- `web-ready`: StatefulSet이 Ready여야 합니다. 제공된 상태에서 이미 통과하는 항목입니다.
- `headless`: `spec.clusterIP`가 `None`이어야 합니다. `clusterIP`를 빼면(`cluster-ip`) 이 항목과 `pod-dns`를 잃습니다. `pod-dns`는 이 항목이 통과해야 평가됩니다.
- `selector`: selector가 정확히 `app: web`이어야 합니다. 다른 값(`wrong-selector`)이나 라벨을 더하면(`extra-selector-label`) endpoint가 비어 이름이 풀리지 않고, `service-answers`와 `pod-dns`는 이 항목이 통과해야 평가됩니다.
- `port`: 이름이 `http`인 포트가 8080이어야 합니다. 80으로 만들면(`wrong-port`) 이 항목과 `service-answers`를 잃지만, Pod 이름은 포트와 상관없이 풀리므로 `pod-dns`는 통과합니다.
- `service-answers`: Service 이름으로 8080에 요청해 `hello from web-`이 응답돼야 합니다. headless Service의 이름은 Pod IP 전체로 풀립니다. `targetPort`를 포트 이름(`http`)으로 적어도 정답입니다(`alternative-named-target-port`).
- `pod-dns`: `reader`의 로그에 두 Pod의 `answered` 줄이 모두 있어야 합니다. Service 이름이 `web`이 아니면(`other-name`) `web-0.web`이 풀리지 않아 모든 Service 항목과 이 항목을 잃습니다.

## 공식 문서
- [Services: headless Services](https://kubernetes.io/docs/concepts/services-networking/service/#headless-services)
- [StatefulSets: stable network ID](https://kubernetes.io/docs/concepts/workloads/controllers/statefulset/#stable-network-id)
- [DNS for Services and Pods](https://kubernetes.io/docs/concepts/services-networking/dns-pod-service/)

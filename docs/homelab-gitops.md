# Zmiany w homelab-gitops

Dwie niezależne części: konfiguracja CoreDNS, z której panel bierze dane,
i sam panel. Zacznij od pierwszej, bo bez niej pas „Ruch DNS” i log zapytań są
puste.

Panel nie zmienia niczego w repo GitOps. Wszystko poniżej wprowadzasz sam.

## 1. CoreDNS

### `apps/coredns/configmap.yaml`

Co się zmienia i po co:

| Dodatek | Po co |
|---|---|
| `metadata` i `log` | log zapytań i kropki w pasie |
| `prometheus :9153` | liczby w pasie |
| `reload` | zmiana Corefile z panelu działa bez restartu |
| blok i plik `home.arpa` | nazwy urządzeń w sieci domowej |
| `static.hosts` | nazwy, które mają mieć też odwrotne zapytania (PTR) |

`metadata`, `log` i `prometheus` działają tylko w bloku, w którym są, więc
powtarzają się w każdym. `reload` wystarczy raz.

Log zawiera wszystkie nazwy, o które pytają urządzenia w domu. Trafia do logów
poda, więc widzi go każdy, kto ma do nich dostęp.

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: coredns-lan
  namespace: lan-dns
data:
  Corefile: |
    k8s.home.arpa:53 {
        errors
        metadata
        log . "{common} {/forward/upstream}"
        prometheus :9153
        file /etc/coredns/db.k8s.home.arpa k8s.home.arpa {
            reload 30s
        }
    }

    home.arpa:53 {
        errors
        metadata
        log . "{common} {/forward/upstream}"
        prometheus :9153
        hosts /etc/coredns/static.hosts {
            fallthrough
        }
        file /etc/coredns/db.home.arpa home.arpa {
            reload 30s
        }
    }

    .:53 {
        errors
        metadata
        log . "{common} {/forward/upstream}"
        prometheus :9153
        health :8080
        ready :8181
        cache 60
        forward . 1.1.1.1 9.9.9.9
        reload
    }

  db.k8s.home.arpa: |
    $ORIGIN k8s.home.arpa.
    $TTL 60

    @ IN SOA ns1.k8s.home.arpa. hostmaster.k8s.home.arpa. (
        2026111401
        3600
        600
        604800
        60
    )

    @ IN NS ns1.k8s.home.arpa.

    ns1 IN A 192.168.1.241
    api IN A 192.168.1.38
    *   IN A 192.168.1.240

  db.home.arpa: |
    $ORIGIN home.arpa.
    $TTL 300

    @ IN SOA ns1.home.arpa. hostmaster.home.arpa. (
        2026122601
        3600
        600
        604800
        60
    )

    @ IN NS ns1.home.arpa.

    ns1    IN A 192.168.1.241
    router IN A 192.168.1.1

  static.hosts: |
    # adres nazwa, na przykład:
    # 192.168.1.50 drukarka.home.arpa
```

Kolejne rekordy dodasz już w panelu. Pliku `static.hosts` panel nie edytuje.

### `apps/coredns/deployment.yaml`

W kontenerze, w `ports`, dopisz port metryk:

```yaml
            - name: metrics
              containerPort: 9153
              protocol: TCP
```

W Service, w `spec`, dopisz:

```yaml
  externalTrafficPolicy: Local
```

Bez tego Service zwykle podmienia adres urządzenia na adres węzła i w logu
wszystkie zapytania wyglądają jak od jednego klienta.

Opcjonalnie ustaw `replicas: 2`. DNS przetrwa wtedy awarię jednego poda, ale
nie awarię węzła, bo węzeł jest jeden.

Zmiana portów w Deployment tworzy nowy pod, więc CoreDNS od razu wczyta nowy
Corefile.

### Sprawdzenie

```powershell
kubectl rollout status deployment/coredns-lan -n lan-dns
```

```powershell
nslookup router.home.arpa 192.168.1.241
```

## 2. Panel

### `apps/coreui`

Trzy pliki. Manifesty pochodzą z tego repo w wersji podanej w `ref`, więc
w GitOps zostają tylko Twoje ustawienia.

`kustomization.yaml`:

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - https://github.com/bartohehe/coreui//deploy?ref=v0.1.0
configMapGenerator:
  - name: coreui-config
    namespace: coreui
    behavior: replace
    files: [config.yaml]
```

`config.yaml`: skopiuj [deploy/config.yaml](../deploy/config.yaml) i uzupełnij
pulę DHCP oraz pulę MetalLB.

Wersję obrazu ustawia `deploy/kustomization.yaml` pod danym tagiem, więc przy
aktualizacji zmieniasz tylko `ref`.

`application.yaml` dla Argo CD. Możesz go zastosować jak pozostałe aplikacje
albo przepisać te pola w interfejsie Argo CD:

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: coreui
  namespace: argocd
spec:
  project: default
  source:
    repoURL: https://github.com/bartohehe/homelab-gitops
    targetRevision: main
    path: apps/coreui
  destination:
    server: https://kubernetes.default.svc
    namespace: coreui
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
```

### Pierwsze uruchomienie

1. Zostaw `readOnly: true` i zsynchronizuj aplikację.
2. Otwórz https://coreui.k8s.home.arpa i sprawdź widok „Stan”: pody gotowe,
   trzy endpointy odpowiadają, w logu pojawiają się zapytania.
3. Zrób krok 3 z tego dokumentu. Bez niego Argo CD cofnie zapisy z panelu.
4. Zmień `readOnly` na `false` i zsynchronizuj. Pod wymieni się sam.

## 3. Kto jest źródłem prawdy

Argo CD przywraca ConfigMap do wersji z gita. Żeby zapisy z panelu zostawały,
aplikacja CoreDNS musi pomijać jego treść. W jej `Application` dopisz:

```yaml
spec:
  ignoreDifferences:
    - kind: ConfigMap
      name: coredns-lan
      namespace: lan-dns
      jsonPointers:
        - /data
  syncPolicy:
    syncOptions:
      - RespectIgnoreDifferences=true
```

Jeśli masz już inne `syncOptions`, dopisz tę linię do nich. Samo
`ignoreDifferences` nie wystarczy: ukrywa różnicę, ale synchronizacja i tak
nadpisałaby dane.

Skutki:

- **Źródłem prawdy staje się klaster.** Wersja w gicie jest używana tylko wtedy,
  gdy ConfigMap jeszcze nie istnieje. Późniejsze zmiany Corefile i stref
  w gicie nic nie zrobią.
- **Zrób to po części 1.** Inaczej nowy Corefile z gita nie trafi do klastra.
- **Kopia zapasowa jest po Twojej stronie.** Co jakiś czas przenieś stan do
  gita:

  ```powershell
  kubectl get configmap coredns-lan -n lan-dns -o yaml
  ```

- Panel dalej ostrzega o Argo CD, bo nie widzi ustawień aplikacji.

Druga możliwość to zostawić git jako źródło prawdy, a panel na stałe
z `readOnly: true`, jako podgląd.

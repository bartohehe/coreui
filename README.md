# coreui

Self-hostowany panel webowy do zarządzania CoreDNS w klastrze Kubernetes:
rekordy stref, Corefile, ścieżka zapytania, ruch na żywo i stan podów.

Backend w Go, frontend w React, całość w jednej binarce i jednym obrazie.

## Uruchomienie lokalne

Potrzebne są [Go](https://go.dev/dl/) 1.27 (starsze pobierze właściwą wersję
samo), [Node.js](https://nodejs.org) 24 i [Task](https://taskfile.dev).
Komendy są takie same na Windows i macOS.

| Narzędzie | Windows | macOS |
|---|---|---|
| Go | `winget install GoLang.Go` | `brew install go` |
| Node.js | `winget install OpenJS.NodeJS` | `brew install node` |
| Task | `winget install Task.Task` | `brew install go-task` |

| Komenda | Co robi |
|---|---|
| `task dev` | backend na danych przykładowych i Vite, http://localhost:5190 |
| `task dev:cluster` | to samo na klastrze z kubeconfig, tylko do odczytu |
| `task build` | binarka z osadzonym frontendem w `bin/` |
| `task run:fake` | buduje i uruchamia binarkę, http://localhost:8090 |
| `task test` | testy Go i Vitest |
| `task check` | testy oraz go vet, staticcheck, tsc i ESLint |
| `task e2e` | test gotowej binarki w przeglądarce (Playwright) |

## Tryb bez klastra

`PANEL_FAKE=1` trzyma wszystko w pamięci: dwie strefy (`home.arpa`
i `k8s.home.arpa`), plik hosts i dwa pody. Dane są w
[internal/store/fake/fixture](internal/store/fake/fixture). Ruch jest zmyślony,
ale odpowiedzi wynikają z bieżących stref i Corefile, więc po edycji się
zmieniają. W panelu widać wtedy znacznik „dane przykładowe”.

## Praca z klastrem

Poza klastrem panel używa kubeconfig tak jak `kubectl`: zmienna `KUBECONFIG`
albo `~/.kube/config`, bieżący kontekst. W podzie używa ServiceAccount.

`task dev:cluster` uruchamia panel w trybie tylko do odczytu. Żeby zapisywać,
ustaw przed startem `PANEL_READ_ONLY=false`
(PowerShell: `$env:PANEL_READ_ONLY = 'false'`).

## Obraz i wydania

GitHub Actions ([ci.yml](.github/workflows/ci.yml)) przy każdej zmianie uruchamia
`task check`, `task e2e`, porównanie z prawdziwym CoreDNS i detektor wyścigów Go.
Potem buduje obraz, uruchamia go i dopiero wtedy publikuje:

| Zdarzenie | Tag obrazu `ghcr.io/bartohehe/coreui` |
|---|---|
| push do `main` | `sha-1a2b3c4` |
| tag git `v0.1.0` | `0.1.0`, `0.1` i `sha-…` |
| pull request | tylko budowa, bez publikacji |

Nowe wydanie: zmień `newTag` w [deploy/kustomization.yaml](deploy/kustomization.yaml),
zrób commit, a potem:

```powershell
git tag v0.1.0
```

```powershell
git push origin v0.1.0
```

Po pierwszej publikacji sprawdź na GitHubie, czy pakiet jest publiczny (Packages →
coreui → Package settings). Z prywatnego klaster nie pobierze obrazu bez hasła.

Budowa lokalna:

```powershell
docker build --platform linux/amd64 -t coreui .
```

```powershell
docker run --rm -e PANEL_FAKE=1 -p 8090:8080 coreui
```

## Wdrożenie przez Argo CD

W [deploy/](deploy) jest baza Kustomize. Krok po kroku, razem ze zmianami
w konfiguracji CoreDNS i przykładem `Application`:
[docs/homelab-gitops.md](docs/homelab-gitops.md).

| Plik | Co robi |
|---|---|
| `rbac.yaml` | konto panelu; w `lan-dns` zmienia tylko ConfigMap i Deployment `coredns-lan` |
| `config.yaml` | ustawienia panelu, na start `readOnly: true` |
| `ingress.yaml`, `certificate.yaml` | https://coreui.k8s.home.arpa przez Traefik |
| `middleware.yaml` | wpuszcza tylko adresy z `192.168.1.0/24` |
| `networkpolicy.yaml` | do poda łączy się tylko Traefik |

ConfigMap CoreDNS musi być zamontowany jako katalog, bez `subPath`. Z `subPath`
kubelet nie aktualizuje plików i CoreDNS nigdy nie zobaczy zmian. Aktualizacja
pliku w podzie trwa do około minuty, potem działa jeszcze interwał `reload`
(domyślnie 30 sekund).

## Dostęp do panelu

Panel nie ma logowania. Kto go otworzy, ten może zmieniać DNS, chyba że działa
z `readOnly: true`. Chronią go dwie rzeczy:

- **Middleware Traefika** sprawdza adres odwiedzającego. Jeśli dostajesz 403
  z domowego komputera, Traefik nie widzi Twojego adresu, bo jego Service ma
  `externalTrafficPolicy: Cluster`. Ustaw `Local`.
- **NetworkPolicy** nie pozwala ominąć Traefika z innego poda. Działa tylko, gdy
  CNI ją egzekwuje. Flannel, domyślny w Talos, tego nie robi.

Przez Tailscale panel prawdopodobnie zwróci 403, bo ruch z routera podsieci
przychodzi z adresem spoza `192.168.1.0/24`. Żeby go wpuścić, dopisz ten adres do
`sourceRange` w `middleware.yaml`. Pokaże go log dostępu Traefika.

## Jak skierować urządzenia na CoreDNS

Panel tego nie robi. Są dwie możliwości:

- **DNS w DHCP routera.** Ustaw `192.168.1.241` jako serwer DNS w ustawieniach
  DHCP. Obejmie to wszystkie urządzenia po odnowieniu dzierżawy. Nie każdy router
  od operatora na to pozwala.
- **Ręcznie na urządzeniu**, w ustawieniach sieci.

Nie dodawaj drugiego, publicznego serwera „na zapas”. Urządzenia pytają serwery
w dowolnej kolejności, więc nazwy domowe działałyby raz tak, raz nie. Pamiętaj
też, że gdy klaster nie działa, urządzenia z samym `192.168.1.241` nie mają DNS.

Przeglądarka z włączonym „bezpiecznym DNS” (DoH) omija CoreDNS.

## Zapis strefy

- Panel podnosi numer seryjny SOA (`RRRRMMDDnn`), bo po nim CoreDNS poznaje,
  że plik się zmienił. Kubelet dostarcza nowy ConfigMap do poda w ciągu około
  minuty.
- Pozostałe pola SOA, domyślny TTL i rekordy typów, których panel nie edytuje,
  zostają bez zmian. Komentarze i `$GENERATE` w pliku strefy przepadają, panel
  uprzedza o tym przed zapisem.
- Gdy ktoś zmieni tę samą strefę w trakcie edycji, panel odmówi zapisu
  i poprosi o wczytanie jej od nowa.

## Zapis Corefile

- Panel czyta Corefile tym samym parserem co CoreDNS. Nie zapisze pliku
  z błędem składni, nieznanym pluginem albo dwoma blokami dla tego samego
  adresu. Argumentów pluginów nie sprawdza, bo zna je tylko CoreDNS.
- Kolejność wykonania pochodzi z `plugin.cfg` CoreDNS 1.15.0
  ([internal/corefile/plugin.cfg](internal/corefile/plugin.cfg)). Gdy w klastrze
  działa inna wersja, panel o tym mówi.
- Bez pluginu `reload` CoreDNS nie zauważy zmiany. Panel uprzedza o tym i ma
  przycisk „Zrestartuj wdrożenie”, który działa jak `kubectl rollout restart`.

## Ścieżka zapytania

Widok pokazuje dwie rzeczy obok siebie:

- **Przewidywanie.** Panel wybiera blok tak jak CoreDNS (najdłuższa pasująca
  strefa na porcie 53) i przechodzi łańcuch pluginów na zapisanym Corefile,
  strefach i pliku hosts. Rozumie `hosts`, `file` (wildcardy, delegacje, CNAME
  także do innej strefy), `cache` i `forward`. Przy pluginach, których nie
  przewiduje, np. `rewrite`, mówi, że wynik jest niepewny.
- **Prawdziwą odpowiedź** od CoreDNS, w układzie jak w `dig`. Różnice w kodzie
  odpowiedzi, fladze `aa` i rekordach są wypisane. Odpowiedź z cache panel
  rozpoznaje po TTL niższym niż w świeżej odpowiedzi.

Zapytanie idzie do `dnsAddress`, a bez niego do Service
`<service>.<namespace>.svc:53`, który działa tylko z klastra. Z komputera ustaw
np. `PANEL_DNS_ADDRESS=192.168.1.241:53`. Na danych przykładowych bez tego
adresu widać samo przewidywanie.

`task test:coredns` uruchamia CoreDNS 1.15.0 w Dockerze na danych
przykładowych i sprawdza, że przewidywanie zgadza się z jego odpowiedziami,
a panel rozumie jego log, metryki i endpointy.
Bez Dockera wystarczy binarka CoreDNS:

```powershell
$env:COREDNS_BIN = 'C:\sciezka\do\coredns.exe'; go test -run CoreDNS ./internal/trace/ ./internal/traffic/
```

## Ruch DNS

Pas u góry każdego widoku bierze dane z dwóch miejsc:

- **Liczby** z metryk każdego poda (`:9153/metrics`), odczytywanych co 5 sekund.
- **Kropki** z logu zapytań. Każda kropka to jedno prawdziwe zapytanie. Naraz
  jest ich najwyżej 18, reszta liczy się tylko w metrykach.

Potrzebne są do tego w każdym bloku serwera:

```
metadata
log . "{common} {/forward/upstream}"
prometheus :9153
```

- Samo `prometheus` słucha na `localhost:9153`, czyli tylko wewnątrz poda.
- Dłuższy format logu mówi, które zapytania poszły do upstreamu. Ze zwykłym `log`
  panel zgaduje po czasie: odpowiedź szybsza niż 1 ms uznaje za cache.
- Odpowiedzi z flagą `aa` panel pokazuje jako lokalne także wtedy, gdy przyszły
  z cache, bo w logu wyglądają tak samo.
- Gdy czegoś brakuje, pas mówi czego i pokazuje linie do wklejenia.
- „Klienci” to liczba różnych adresów w logu. Service z domyślnym
  `externalTrafficPolicy: Cluster` zwykle podmienia adres urządzenia na adres
  węzła i wtedy wszyscy wyglądają jak jeden klient. Pomaga `Local`.
- Adresy podów działają tylko w klastrze, więc przy `task dev:cluster` metryk
  zwykle nie ma, a liczby pochodzą z logu.
- Konto panelu potrzebuje uprawnienia `get` dla `pods/log`.

## Stan

- **Pody:** stan, węzeł, restarty i wiek. Gdy kontener nie działa, widać powód
  podany przez Kubernetes, np. `CrashLoopBackOff`.
- **Endpointy z Corefile:** co 10 sekund panel pyta każdy pod o `/health`,
  `/ready` i `/metrics` pod adresami z zapisanego Corefile. Tak jak metryki
  działa to tylko w klastrze.
- **Log zapytań:** ostatnie 200 zapytań ze wszystkich podów. Filtruje się po
  nazwie, kliencie i kodzie odpowiedzi. „Zatrzymaj listę” pozwala spokojnie
  czytać, nowe zapytania zbierają się w tle.
- **Nazwa klienta** obok adresu pochodzi z rekordu PTR, potem z pliku hosts,
  a na końcu z rekordów A i AAAA w strefach. Gdy wszystkie zapytania mają jeden
  adres, panel podpowiada, że podmienia go Service.

## Argo CD

Jeśli ConfigMap jest w repo GitOps, Argo CD cofnie zmiany z panelu przy
następnej synchronizacji, a z self-heal od razu. Panel rozpoznaje to po
adnotacjach i etykietach na ConfigMap i ostrzega. Nie widzi ustawień samej
aplikacji, więc ostrzeżenie zostaje także wtedy, gdy ma ona `ignoreDifferences`.
Potrzebne ustawienia opisuje
[docs/homelab-gitops.md](docs/homelab-gitops.md#3-kto-jest-źródłem-prawdy).

## Konfiguracja

Panel czyta `config.yaml` z katalogu roboczego albo plik wskazany przez
`PANEL_CONFIG`. Wzór z opisem pól: [config.example.yaml](config.example.yaml).
Zmienne środowiskowe mają pierwszeństwo przed plikiem.

| Zmienna | Pole w pliku | Domyślnie |
|---|---|---|
| `PANEL_ADDR` | `addr` | `:8080` |
| `PANEL_LOG_LEVEL` | `logLevel` | `info` |
| `PANEL_CLUSTER` | `cluster` | brak |
| `PANEL_NAMESPACE` | `namespace` | `lan-dns` |
| `PANEL_CONFIGMAP` | `configMap` | `coredns-lan` |
| `PANEL_DEPLOYMENT` | `deployment` | `coredns-lan` |
| `PANEL_SERVICE` | `service` | `coredns-lan` |
| `PANEL_DNS_ADDRESS` | `dnsAddress` | adres z `service` |
| `PANEL_READ_ONLY` | `readOnly` | `false` |
| `PANEL_UPSTREAM` | `upstream` | adres z pluginu `forward` |
| `PANEL_FAKE` | tylko zmienna | `0` |

Podsieci do mapy adresów ustawia się tylko w pliku (`subnets`). Do uzupełnienia
własnymi wartościami: pula DHCP routera, adres węzła i pula MetalLB.

## Ograniczenia

- Panel nie ma logowania, patrz [Dostęp do panelu](#dostęp-do-panelu).
- Zapisu z panelu nie ma w historii gita. Kopię ConfigMap trzeba robić samemu.
- Pliki stref z `$INCLUDE` nie są obsługiwane. Plik wspólny dla kilku stref jest
  tylko do odczytu.
- Panel nie tworzy plików stref. Gdy dodasz do Corefile nową strefę, jej plik
  trzeba dopisać do ConfigMap poza panelem.
- `import` pliku w Corefile nie jest obsługiwany. Import snippetów z tego
  samego pliku działa.

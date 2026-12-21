# coreui

Self-hostowany panel webowy do zarządzania CoreDNS w klastrze Kubernetes:
rekordy stref, Corefile, ścieżka zapytania, ruch na żywo i stan podów.

Backend w Go, frontend w React, całość w jednej binarce.

**Stan prac:** faza 1 z 7. Działa szkielet na danych przykładowych: odczyt
stref z Corefile, nawigacja i motywy. Połączenie z klastrem dojdzie w fazie 2.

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
| `task build` | binarka z osadzonym frontendem w `bin/` |
| `task run:fake` | buduje i uruchamia binarkę, http://localhost:8090 |
| `task test` | testy Go i Vitest |
| `task check` | testy oraz go vet, staticcheck, tsc i ESLint |

## Tryb bez klastra

`PANEL_FAKE=1` trzyma wszystko w pamięci: dwie strefy (`home.arpa`
i `k8s.home.arpa`), plik hosts i dwa pody. Dane są w
[internal/store/fake/fixture](internal/store/fake/fixture). W panelu widać
wtedy znacznik „dane przykładowe”.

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

- Panel nie ma logowania. Powinien być dostępny tylko z sieci domowej.
- `import` pliku w Corefile nie jest obsługiwany. Import snippetów z tego
  samego pliku działa.

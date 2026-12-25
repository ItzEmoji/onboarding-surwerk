# Surrwerk Tickets

Ticketsystem für den Ein- und Austrittsprozess der fiktiven Surrwerk AG. Schulprojekt für das
Modul M431, **nicht für den produktiven Einsatz bestimmt**.

Der Aufbau und der Stand der Arbeiten stehen in [`docs/plan.md`](docs/plan.md).

## Entwicklung

| Zweck | Mit `make` | Ohne `make` (Windows) |
|---|---|---|
| Tests | `make test` | `go test ./...` |
| API-Beschreibung prüfen | `make check-api` | `go test -count=1 -run TestOpenAPI ./internal/web` |
| Programm bauen | `make build` | `go build -o out/surrwerk-tickets.exe ./cmd/surrwerk-tickets` |
| Release-Archiv bauen | `make dist-all` | `go run ./tools/dist` |

## Lizenz

GPLv3, siehe [`LICENSE.md`](LICENSE.md).

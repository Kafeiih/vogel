# Guía para agentes

<!-- vogel:only begin -->
> En el repositorio de vogel, este directorio es la plantilla que copia
> `create-vogel-app`: lo que sigue describe el servicio que genera.

<!-- vogel:only end -->
Servicio HTTP en Go generado con [vogel](https://github.com/kafeiih/vogel)
(`create-vogel-app`). `vogel.json` registra la versión de la plantilla y las
opciones con que se generó; no se edita a mano salvo para crearlo en un
servicio que no lo tiene.

## Estructura

- `cmd/api`: el binario de la API.
<!-- vogel:component worker begin -->
- `cmd/worker`: el worker de trabajos en background (River).
<!-- vogel:component worker end -->
- `internal/domain`, `internal/application`, `internal/infrastructure`,
  `internal/interfaces/http`: las capas, de adentro hacia afuera. Las
  dependencias apuntan hacia `domain`, nunca al revés.
- `api/openapi.yaml`: el contrato. `make generate` regenera el código que sale
  de él; `make lint-api` lo valida.
- `internal/infrastructure/database/migrations`: las migraciones SQL.
- `deploy/`: docker-compose, `env.example` y el runbook.
- `docs/`: guías de uso.

## Comandos

- `make test`: tests unitarios (sin Docker). `make test-integration` necesita
  Docker.
- `make lint`: golangci-lint.
- `make build`: compila la API en `bin/`.
- `make dev`: levanta la API contra `DATABASE_URL`.

Antes de dar un cambio por terminado: `go build ./...`, `make test` y
`make lint`.

## Actualizar desde la plantilla

Las versiones nuevas de vogel traen cambios en la plantilla (seguridad, CI,
marca). Para traerlos a este servicio:

1. El árbol de git tiene que estar limpio (`git status --porcelain` vacío).
2. Ejecutar
   `go run github.com/kafeiih/vogel/cmd/create-vogel-app@<versión> upgrade --json`
   desde el directorio del servicio (o con `--dir`). Imprime un objeto JSON:
   los archivos de cada tipo, el `changelog` de la plantilla entre las dos
   versiones, los pasos siguientes (`next`) y el código de salida. Si falta
   `vogel.json`, `error.record` sugiere el registro a escribir: revisarlo con
   quien pidió la actualización antes de crearlo.
3. Resolver cada archivo de `files.conflicts`: los conflictos de texto están
   entre `<<<<<<< actual` y `>>>>>>> <versión>`. Conservar el cambio propio del
   servicio y el de la plantilla; el `changelog` explica el de la plantilla.
4. Ejecutar los comandos de `next`: `go mod tidy`, build y tests.
5. Mostrar `git diff`. El comando nunca hace commit; el commit lo decide quien
   pidió la actualización.

Si el servicio vive en un monorepo generado por bluprint (`services/api`),
actualizar desde la raíz con `create-bluprint-app upgrade`, que también
actualiza el front y llama a `create-vogel-app upgrade` por su cuenta.

---
name: vogel-upgrade
description: Actualiza este servicio con los cambios de una versión nueva de la plantilla de vogel (create-vogel-app upgrade). Usar cuando se pide actualizar el servicio, traer los cambios de vogel o subir la versión de la plantilla.
---

# Actualizar el servicio desde la plantilla de vogel

`vogel.json` dice con qué versión de vogel y con qué opciones se generó el
servicio. `create-vogel-app upgrade` regenera esa versión y la nueva con las
mismas opciones y combina cada archivo en tres vías.

1. **Comprobar el árbol.** `git status --porcelain` tiene que estar vacío. Si
   no lo está, preguntar si hacer commit o stash; no seguir con cambios
   pendientes.
2. **Elegir la versión.** La última publicada, salvo que se pida otra:
   `go list -m -versions github.com/kafeiih/vogel` (la última de la lista).
3. **Ejecutar.**
   `go run github.com/kafeiih/vogel/cmd/create-vogel-app@<versión> upgrade --json`
   desde el directorio del servicio. stdout es un solo objeto JSON
   (`"schema": "vogel.upgrade/v1"`); el progreso va a stderr.
   - Con `error`: `error.code` dice qué pasó. `no-record` trae en
     `error.record` el `vogel.json` sugerido; mostrarlo y confirmarlo antes de
     escribirlo, y volver a ejecutar. `usage` (por ejemplo, la versión no es
     más nueva) no se reintenta igual.
   - Sin `error`: seguir.
4. **Leer el `changelog`.** Son las entradas del CHANGELOG de vogel entre las
   dos versiones: explican por qué cambió cada archivo de la plantilla.
5. **Resolver `files.conflicts`.** En los archivos de texto, cada conflicto está
   entre `<<<<<<< actual` (lo del servicio) y `>>>>>>> <versión>` (lo de la
   plantilla). Conservar las dos intenciones; si son incompatibles, preguntar.
   Un binario, un symlink o un directorio donde la plantilla tiene un archivo
   quedó como estaba: decidir con quien pidió la actualización. Revisar también
   `files.kept` (la plantilla los quitó, pero el servicio los cambió) y
   `newComponents`.
6. **Ejecutar `next`.** Cada paso trae `run` y `dir`: `go mod tidy`, después
   `go build ./... && go test ./...`. Si algo falla, corregirlo dentro del
   alcance de la actualización.
7. **Mostrar el resultado.** Un resumen (versiones, archivos, conflictos
   resueltos y cómo) y `git diff`. No hacer commit salvo que se pida; un buen
   mensaje es `chore: upgrade the template to vogel <versión>`.

# Changelog

Todos los cambios relevantes de `vogel`. El formato sigue
[Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/) y el versionado,
[SemVer](https://semver.org/lang/es/). La política de estabilidad está en
[`docs/STABILITY.md`](docs/STABILITY.md).

## [Unreleased]

## [0.36.0] — 2026-12-20

### Agregado

- **`create-vogel-app upgrade --json`: el resultado para agentes y scripts.**
  Imprime en stdout un solo objeto JSON (`"schema": "vogel.upgrade/v1"`): los
  archivos actualizados, combinados, agregados, quitados, en conflicto,
  conservados y borrados; el changelog de la plantilla entre las dos versiones;
  los pasos siguientes como comandos con su directorio (`go mod tidy`, build y
  tests, `git diff`) y el código de salida. El progreso pasa a stderr. Las
  negativas y los errores también son un objeto, con `error.code`,
  `error.message` y, sin `vogel.json`, el registro sugerido. Los códigos de
  salida no cambian.
- **Guía para agentes en cada servicio generado.** `AGENTS.md` (estructura,
  comandos y cómo actualizar desde la plantilla, sin las partes de los
  componentes quitados), `CLAUDE.md`, que lo importa, y el skill
  `.claude/skills/vogel-upgrade/SKILL.md` con el procedimiento de
  `upgrade --json` de punta a punta. En modo monorepo (`--subdir`) no se
  escribe `.claude/`. El `.gitignore` de vogel ignora ahora solo el `.claude/`
  de la raíz, para que el de la plantilla se publique.
- **`upgrade` muestra por qué cambió la plantilla.** Lee el `CHANGELOG.md` del
  tarball de la versión nueva (el que ya descarga) y, al final de su salida,
  imprime las entradas de las versiones posteriores a la registrada hasta la
  nueva.

## [0.35.0] — 2026-12-20

### Agregado

- **`create-vogel-app upgrade`: trae los cambios de la plantilla a un servicio ya generado.** Lee `vogel.json`, genera en un directorio temporal la plantilla de esa versión y la de la versión destino (la del comando, o `--version`) con las mismas opciones, y combina cada archivo en tres vías con `git merge-file`: reemplaza lo que el servicio no tocó, mezcla lo que cambiaron los dos y deja los conflictos marcados (`<<<<<<< actual` / `>>>>>>> vX.Y.Z`), agrega y borra archivos según la plantilla sin perder cambios propios, y no toca lo que solo existe en el servicio. Con `subdir` también actualiza los workflows y el `dependabot.yml` de la raíz del monorepo. Exige el árbol de git sin cambios pendientes, nunca hace commit y termina con código 1 si quedan conflictos. A un servicio sin `vogel.json` le muestra cuál escribir, con la versión que encuentra en el historial. `upgrade` deja de servir como nombre de proyecto.

## [0.34.0] — 2026-12-20

### Agregado

- **Boilerplate: la firma VimK en la API.** Al arrancar en una terminal (`make run`), la API muestra la firma `vk` en braille; sin terminal (Docker, CI, producción) no la imprime y el log no cambia. Sirve además `GET /favicon.ico` y `GET /icon.svg` con el ícono VimK, embebidos en el binario, públicos como `/healthz` y con `Cache-Control: public, max-age=86400`, para que la pestaña del navegador lo muestre al abrir la API. Ninguna ruta existente cambia.

## [0.33.0] — 2026-12-20

### Agregado

- **`create-vogel-app` muestra la firma `vk`** (el mismo arte en braille de `create-bluprint-app`) al inicio del modo interactivo y de `--help`. Una ejecución con `--yes` o sin terminal (CI, `create-bluprint-app`) no la imprime, así que su salida no cambia.

## [0.32.0] — 2026-12-19

### Agregado

- **`create-vogel-app` registra con qué se generó cada servicio en `vogel.json`**, en la raíz del servicio (en `--subdir` dentro de un monorepo): la versión de la plantilla, `name`, `owner`, `module`, `subdir` (solo en un monorepo), `auth`, `authz` y los componentes conservados. El `require` de vogel en `go.mod` sube con cada actualización; `version` sigue diciendo de qué plantilla salió el código copiado, para poder traer los cambios de una plantilla nueva (README, «Con qué se generó»). El archivo entra en el primer commit.

## [0.31.0] — 2026-12-19

### Agregado

- **`document/firmagob`: `document.Signer` contra FirmaGob, la firma electrónica avanzada (FEA) del Estado de Chile**, sin SDK, solo PDF (API Firma v2, `POST {base}/firma/v2/files/tickets`).
  - **Uso:** `Client.SignPDF(ctx, pdf, Request)` firma y devuelve el PDF firmado; `Client.Signer(Request)` ata los datos de una firma (RUN, propósito, OTP, descripción, `Layout`) y devuelve un `document.Signer`. `document.Signer` no cambia. Firma atendida con `Request.OTP`; sin OTP, firma desatendida (no se envía la cabecera `OTP`).
  - **Token:** JWT HS256 firmado con `Config.Secret` (mínimo 32 bytes) con `run`, `entity`, `purpose` y `expiration` en hora de Santiago (`Config.TokenTTL`, 5 min por defecto, máximo 30). La zona horaria va embebida (`time/tzdata`), así que funciona sin tzdata en el sistema.
  - **Validaciones antes de enviar:** `RUN` solo dígitos, sin puntos, guion ni dígito verificador; propósito y descripción obligatorios; una solicitud de más de 5 MB, contados como 5.000.000 bytes (`ErrRequestTooLarge`), no se envía, y un 413 de FirmaGob devuelve el mismo error (envuelve además `ErrRejected`). La respuesta debe traer `status` `OK`, contenido base64 y `checksum_original` igual al SHA-256 enviado; un `otpExpired` verdadero falla con `ErrOTPInvalid`.
  - **Errores:** `ErrRejected` (400, 404: reintentar no sirve), `ErrOTPInvalid` (412, estado 401 o mensaje de OTP; envuelve `ErrRejected`), `ErrOTPLocked` (429; envuelve `ErrRejected`), `ErrUnavailable` (500, 502, 503, 504, red, timeout; no prueba que no se haya firmado), `ErrUnexpectedStatus`, `ErrInvalidResponse` (un 200 cuyo cuerpo no se pudo leer o validar: el resultado de la firma es incierto, no se debe reintentar a ciegas) y `ErrResponseTooLarge` (una respuesta 200 que supera `MaxResponseBytes`; envuelve además `ErrInvalidResponse`, porque la firma pudo haberse hecho). El texto de FirmaGob se conserva acotado; el secreto, `api_token_key`, el JWT y el OTP nunca aparecen en un error, y `Config`, `Request` y el cliente los ocultan al imprimirse.
  - **Transporte:** exige `https` salvo para un host loopback y nunca sigue redirecciones, porque `net/http` reenviaría el cuerpo y la cabecera `OTP` al host nuevo.
  - **FirmaGob no guarda documentos ni entrega código de verificación:** quien integra conserva el PDF firmado (por ejemplo con `document`) y agrega su propia verificación.
  - **Pruebas:** un test en vivo contra el ambiente de pruebas (solo firma desatendida) detrás del tag `firmagob_live`, con las credenciales en variables de entorno `FIRMAGOB_*`.
  - **Estabilidad:** experimental (`docs/STABILITY.md`).
- **`document`: la documentación del paquete y de `Signer` apunta a `document/firmagob`.** Solo documentación; la interfaz no cambia.

### Cambiado

- **Dependencias:** suben las del grupo `gomod-root` (AWS SDK 1.50, `credentials` 1.22, `service/s3` 1.119, `zitadel/oidc` 3.55.1, gRPC 1.86, `golang.org/x/text` 0.45), que pasan a ser las versiones mínimas para quien consume `vogel`. En el boilerplate, `oapi-codegen` 2.9.0 con el código regenerado (las respuestas HTTP no cambian) y la imagen de Gotenberg 9.14.0 en `docker-compose`. La API no cambia.

## [0.30.1] — 2026-12-18

### Cambiado

- **`create-vogel-app --auth oidc`: los `env.example` generados traen `OIDC_ROLES_CLAIM=roles` activo**, en vez de comentado. Sin ese valor el servicio no lee roles del token, así que todo usuario recibía 403 en las rutas con permisos. Un proveedor que publica los roles en otro claim (`realm_access.roles` en Keycloak, un claim con URL en Auth0) sigue necesitando ajustarlo. La salida con `--auth zitadel` no cambia.

## [0.30.0] — 2026-12-18

### Agregado

- **`auth/oidc`: adaptador de `auth.Authenticator` para cualquier proveedor OpenID Connect estándar** (Google, Auth0, Keycloak, un Zitadel propio...), sin el SDK de Zitadel.
  - **Verificación local:** descubre el emisor (`Config.Issuer`) y verifica el JWT con las JWKS en caché, que se refrescan ante un `kid` desconocido. Acepta solo `RS256`, `ES256` y `PS256`. Valida firma, `iss`, `aud` (`Config.Audience`, obligatoria), `exp`, `nbf` e `iat`, con un minuto de tolerancia.
  - **Principal:** `sub` es el `UserID`; `preferred_username` o `email`, el `Username`. Los roles salen del claim de `Config.RolesClaim`, con ruta de puntos (`roles`, `realm_access.roles`); vacío, sin roles.
  - **Errores:** como `auth/zitadel`, envuelven `auth.ErrUnauthenticated`, o `auth.ErrServiceUnavailable` cuando falla la descarga de claves del emisor. `HTTPTimeout` y `WrapTransport` acotan y permiten trazar cada llamada al emisor.
  - **Límites hacia el emisor:** timeout por llamada, respuestas de discovery y JWKS de hasta 1 MiB, sin seguir redirecciones, y descargas de JWKS separadas al menos `Config.JWKSRefreshMinInterval` (30 s por defecto). Un token con `kid` desconocido dentro del intervalo se rechaza con `ErrUnauthenticated` sin llamar al emisor, así que un cliente anónimo no puede hacer que el servicio golpee al emisor en cada request. Tras una rotación de claves, la clave nueva se acepta como mucho ese intervalo después.
  - **Dependencia nueva:** `github.com/coreos/go-oidc/v3`, que ya usa `go-jose/v4`, presente en el módulo.
  - **Estabilidad:** experimental (`docs/STABILITY.md`).
- **`create-vogel-app --auth zitadel|oidc` elige el adaptador de autenticación del servicio generado.** Con `oidc` el proyecto usa `auth/oidc` y su configuración pasa a `OIDC_ISSUER`, `OIDC_AUDIENCE`, `OIDC_ROLES_CLAIM` y `OIDC_HTTP_TIMEOUT`; el código, los `env.example`, el README y la documentación generados no mencionan a Zitadel. Sin el flag, o con `--auth zitadel`, la salida es idéntica a la de antes. Requiere el boilerplate de esta versión: con `--version` anterior falla con un error de uso.
- **`authz/local`: `authz.Checker` en el proceso, sin Cerbos ni otro servicio.** La política es un archivo YAML (`version: 1`, roles → tipo de recurso → acciones) que se carga al arrancar.
  - **Semántica:** niega por defecto, coincidencia exacta, sin comodines; un principal sin roles recibe `false` (403 en `RequirePermission`), nunca un error (503). Inmutable tras cargarse y seguro para uso concurrente; `Rules()` devuelve una copia para comparar la política con la tabla de rutas.
  - **Validación estricta:** versión desconocida, claves desconocidas, roles vacíos, recursos sin acciones, acciones vacías y entradas duplicadas hacen fallar la carga, con un error que nombra el archivo.
  - **Dependencia:** `go.yaml.in/yaml/v3`, ya presente en el módulo.
  - **Estabilidad:** experimental (`docs/STABILITY.md`).
- **`create-vogel-app --authz cerbos|local` elige el adaptador de autorización del servicio generado.** Con `local` el proyecto usa `authz/local` con la política en `cmd/api/authz-policy.yaml` (embebida en el binario, equivalente a las políticas de Cerbos del boilerplate, bpms incluido) y no lleva el directorio `cerbos/`, el servicio, la imagen, las variables `CERBOS_*` ni los jobs de CI de Cerbos; el arranque ya no consulta a un PDP. `--authz local` quita el componente `cerbos` y es incompatible con `--with cerbos`. El valor por defecto es `cerbos` y su salida no cambia. `check-generated.sh` construye y prueba cuatro combinaciones nuevas con `--authz local` y falla ante cualquier mención de Cerbos.

## [0.29.0] — 2026-12-14

### Agregado

- **`create-vogel-app --subdir <ruta>` genera el servicio dentro de un monorepo.**
  - **Workflows:** los workflows del boilerplate pasan a `.github/workflows/<último segmento>-*.yaml`, en la raíz del repositorio. Todos sus pasos corren desde la carpeta del servicio.
  - **Release:** el release usa tags `<último segmento>-vX.Y.Z`.
  - **Detector de cambios:** cuenta solo los archivos del servicio. Un pull request que no lo toca saltea los jobs pesados. Los cambios en sus workflows o en `dependabot.yml` de la raíz cuentan como código. Si el diff no se puede leer, el job falla y los jobs pesados corren igual.
  - **Dependabot:** `dependabot.yml` pasa a la raíz, con los directorios del servicio.
  - **Archivos existentes:** si en la raíz ya existe alguno de esos archivos, no lo pisa y termina con error.
  - **Git:** el comando no hace `git init`.
  - **Sin el flag:** la salida es la misma de antes.
- **Boilerplate: `image-ref.sh` acepta un `TAG_PREFIX` opcional** (por ejemplo `api-`). Con ese prefijo publica `api-v1.2.3` como versión `1.2.3` y rechaza los tags que no lo llevan. Sin `TAG_PREFIX` se comporta igual que antes.

## [0.28.0] — 2026-12-11

### Cambiado

- **Boilerplate: CI más barato sin quitar checks.** Lint, build y tests unitarios pasan
  a un solo job, `Lint + Unit + Build`, con una cache de Go que se vuelve a guardar en
  cada push a `main`. La cache de `setup-go` usaba solo `go.sum` como clave y no se
  reescribía nunca, así que se recompilaba todo en cada run. El build usa `-race`
  para reutilizar lo que compilan los tests. Los pull requests que solo cambian
  documentación saltan ese job, `govulncheck` y Trivy (`code-changed.sh`, que falla
  cerrado). En un servicio ya generado, los checks obligatorios `Lint` y `Unit tests`
  se reemplazan por `Lint + Unit + Build` y `Detect code changes`.

### Seguridad

- **Toolchain de Go a `go1.26.12` y `golang.org/x/net` a v0.64.0, en el módulo raíz y
  en `examples/boilerplate`.** Cierra `GO-2026-7039`, `GO-2026-7049`, `GO-2026-7051` y
  `GO-2026-7052` en `net/http`, de la biblioteca estándar. Suben también las dependencias del grupo `gomod-root`
  (AWS SDK, OpenTelemetry 1.48, `zitadel/oidc` 3.53.2, `cerbos-sdk-go` 0.4.6) y
  `oapi-codegen/runtime` 1.10.0 en el boilerplate. La API no cambia.

## [0.27.0] — 2026-12-09

### Agregado

- **`audit`: `audit_log` particionada por año, con retención por partición.** Las
  migraciones `003` y `004` convierten la tabla sin copiar filas, y las funciones SQL
  `vogel_audit_log_ensure_partitions(integer)` y `vogel_audit_log_detach_expired(interval)`
  mantienen las particiones. `audit/postgres.Repository` expone `EnsurePartitions(ctx,
  yearsAhead)`, que crea por adelantado las particiones anuales (idempotente), y
  `DetachExpired(ctx, retention)`, que separa las que ya salieron de la retención y
  devuelve sus nombres sin borrar nada. Reemplaza al `DELETE` con triggers deshabilitados
  de `002` en las bases convertidas. Ver `docs/MIGRATION_GUIDE.md`.
- **Boilerplate: provisión de particiones de `audit_log`.** El worker registra un job
  periódico de River (`audit_ensure_partitions`, diario y al arrancar) que llama a
  `EnsurePartitions(ctx, 2)`, y la API lo llama una vez al arrancar (un fallo solo se
  registra). `deploy/initdb/runtime-grants.sql` da `EXECUTE` sobre la función de creación
  al rol de ejecución, no sobre la de retención, y limita cada partición a `SELECT` e
  `INSERT`.

- **Benchmarks y gate de memoria en CI.** Benchmarks sin Postgres ni red para los caminos
  que corren en cada request o paso de un flujo: middlewares y respuestas de `httpx`,
  `request`, `validation`, `logger` y `reqctx`, el motor de `workflow`, el registro de
  `action`, `idempotency` y la autenticación de `auth/zitadel`. El job `Benchmarks` compara
  cada PR contra su base con `benchstat` y falla si `allocs/op` sube más de un 1% o más de 200
  allocs, o `B/op` más de un 5%, de forma significativa. Un benchmark roto en la base solo
  genera un aviso. `sec/op` solo se informa. Ver `CONTRIBUTING.md`.

### Cambiado

- **`audit_log` es ahora una tabla particionada.** Su clave primaria es `(id, created_at)`
  en lugar de `(id)`, y las filas viven en particiones anuales (`audit_log_y<AAAA>`; las
  anteriores a la conversión, en `audit_log_legacy`). `GetByID` sigue buscando por `id`
  (recorre el índice de cada partición). Una aplicación que referencie `audit_log(id)` desde
  una clave foránea debe cambiarla: ya no hay una restricción única solo sobre `id`.
- **Nuevo procedimiento de retención.** Se separa la partición vencida con `DetachExpired`
  (o `vogel_audit_log_detach_expired`), se archiva y se elimina con `DROP TABLE`. Se ejecuta
  como dueño de la tabla. El `DELETE` con triggers deshabilitados descrito en `002` solo
  sigue valiendo en una base que no aplicó `003` y `004`.
- **Requiere PostgreSQL 13 o superior** (triggers por fila sobre tablas particionadas).
  Verificado en 13 (`003`, `004`, `Down`, creación de particiones y append-only); la suite
  de la librería corre contra 17.
- **`EnsurePartitions` puede fallar por `lock_timeout`.** Crear la partición del año nuevo
  toma un `ACCESS EXCLUSIVE` sobre `audit_log` y falla a los 5 s (SQLSTATE `55P03`) en
  lugar de esperar. Es reintentable: el job del boilerplate devuelve el error (River lo
  reintenta) y se repite cada día, con 2 años de margen.

### Migraciones

- **`003_audit_log_partition_prepare.sql`** es `NO TRANSACTION` (goose ejecuta cada
  sentencia por separado): construye `idx_audit_log_id_created`, un índice único sobre
  `(id, created_at)`, con `CREATE UNIQUE INDEX CONCURRENTLY`, y agrega y valida
  `audit_log_created_at_cutoff`, un `CHECK (created_at < <corte>)`. El corte es el
  próximo 1 de enero UTC (el siguiente si faltan menos de 7 días). Ninguna de las dos
  operaciones bloquea los `INSERT`: el índice espera a las transacciones antiguas, y
  los `ALTER TABLE` breves tienen `lock_timeout` de 5 s (mientras esperan su lock, las escrituras pueden pausarse hasta 5 s). En una tabla grande puede tardar
  (lee la tabla una vez); si falla a mitad queda aplicada parte del trabajo, y se puede
  volver a correr: reconstruye un índice `INVALID` y reutiliza o reemplaza el `CHECK`.
- **`004_audit_log_partition_convert.sql`** es transaccional y arranca con
  `SET LOCAL lock_timeout = '5s'`: si no consigue el lock de `audit_log` en 5 s falla sin
  haber cambiado nada. Mientras espera ese `ACCESS EXCLUSIVE`, los `INSERT` de auditoría
  nuevos se encolan detrás: las escrituras pueden pausarse hasta 5 s (con 200 mil filas y
  carga, la migración tardó 96 ms y no hubo `INSERT` fallidos). Si falla, reintentar con
  `migrate up` cuando haya menos tráfico. Si alguna clave foránea referencia
  `audit_log(id)`, `004` falla (y se revierte limpiamente) al reemplazar la clave primaria
  anterior: hay que eliminar o ajustar esas claves antes. Renombra la tabla a
  `audit_log_legacy`, crea el padre particionado, engancha la tabla anterior sin escanearla
  y copia al padre los privilegios que tenía. Solo toca el catálogo, así que el lock dura
  lo mismo con una tabla de millones de filas.
- **Hay que correr `003` y `004` juntas** (`migrate up` las aplica en orden, una tras otra).
  `004` falla con un mensaje claro, sin cambiar nada, si `003` no terminó. El `CHECK` de
  `003` rechaza filas posteriores al corte, así que no hay que dejar `003` aplicada sin
  `004` más allá de la fecha de corte: si `004` corre después de esa fecha, todo `INSERT` en
  `audit_log` falla por el `CHECK audit_log_created_at_cutoff`. Si un despliegue quedó
  detenido después de `003` durante días, correr `003` de nuevo (`down` y `up`) antes de
  `004`. Si `004` falla (por ejemplo por el `lock_timeout`), reintentar `migrate up`
  enseguida.
- **`Down` de `004`/`003`**: restaura una tabla `audit_log` simple con todas las filas,
  incluidas las de las particiones anuales, copiándolas a `audit_log_legacy` (es el único
  paso que mueve filas). Falla si `audit_log_legacy` ya se separó por retención, y las
  particiones separadas antes no se restauran. Reconstruye la clave primaria `(id)`.

## [0.26.0] — 2026-11-30

### Agregado

- **`workflow`: linaje de ramas.** `Scope.SplitToken` es el token que consumió el split y
  `Scope.JoinToken` el que emitió el join. `BranchLineage(scopes, token)` los recorre y
  devuelve un `Lineage`: los tokens que llevaron la rama hasta el primero del caso, y los
  bloques de los que salió por un join, con sus scopes anidados. `Lineage.Complete` avisa
  si el recorrido se detuvo antes de llegar al primer token del caso. `GuardInput.Lineage` lo
  trae calculado desde la copia de trabajo de la llamada. Así una aplicación puede
  mostrarle a cada rama solo la raíz y su camino, también con splits anidados. Un scope
  es el bloque entero, no una rama, así que filtrar por scope no alcanza.

### Migraciones

- **`012_workflow_scope_lineage.sql`** agrega `workflow_scope.split_token` y
  `join_token`, nulas y sin clave foránea, y las rellena desde los eventos `split` y
  `joined`. Es obligatoria antes de desplegar. Si un binario anterior sigue escribiendo
  después de migrar, hay que volver a correr el relleno (`docs/MIGRATION_GUIDE.md`). Los
  eventos y su esquema no cambian. Un `Repository` propio debe persistir los dos campos.

### Corregido

- **`docs/workflow.md`** decía que guardar cada dato con su scope bastaba para separar
  las ramas. No basta: todas las ramas de un bloque comparten el scope.

## [0.25.0] — 2026-11-30

### Agregado

- **`workflow`: guards por token.** `Engine.RegisterTokenGuard(nombre, TokenGuardFunc)`
  registra una guard que recibe un `GuardInput`: el `Case` de siempre, el `Token` que
  se mueve y `Scopes`, la ascendencia de su scope hasta la raíz. Así una condición que
  se evalúa dentro de una rama paralela sabe qué rama la dispara. `Scopes` ya incluye
  el scope que un split abrió en la misma llamada. Se usa en todas las evaluaciones de
  guards: `Available`, `Move`, nodos de decisión, splits inclusivos y `Expire`.
  `GuardFunc` y `RegisterGuard` no cambian. Las dos registraciones comparten los
  nombres, y gana la última.
- **`workflow`: lectura de scopes.** `Engine.Scopes(ctx, db, caseID)` devuelve todos
  los scopes del caso, ordenados por `OpenedSeq`. `ScopeAncestry(scopes, id)` recorre
  un scope hasta la raíz. Son de solo lectura y no tocan el esquema.

## [0.24.0] — 2026-11-27

### Agregado

- **`action`: handlers por prefijo.** `Registry.RegisterPrefix(prefijo, Handler)` atiende
  todo efecto cuyo nombre empieza con el prefijo y tiene al menos un carácter más, así
  una definición publicada en tiempo de ejecución puede nombrar `document:comprobante` y
  `document:acta` con una sola registración. Un nombre exacto (`Register`) gana sobre un
  prefijo y el prefijo más largo gana sobre uno más corto. Un prefijo vacío o repetido se
  rechaza, y un nombre exacto y un prefijo con el mismo texto no chocan. `HasEffect`
  resuelve igual que el worker, así que `Engine.Register` sigue fallando con
  `ErrUnknownEffect` ante un nombre fuera de todo prefijo, pero ya no valida la clave
  después del prefijo. Los trabajos, la unicidad, `Run.IdempotencyKey()` y las filas de
  `action_attempt` usan el nombre completo. `Args` no cambia, así que los trabajos ya
  encolados y los handlers exactos siguen igual. `Run.SystemActor().ID` queda como
  `vogel_action:document:acta`, con más de un `:`.

### Seguridad

- **Toolchain de Go a `go1.26.11` y `golang.org/x/net` a v0.62.0, en el módulo raíz y
  en `examples/boilerplate`.** Cierra `GO-2026-6859` en `net/http`, de la biblioteca
  estándar, y `CVE-2026-78661` en `golang.org/x/net/html`. La API no cambia.
- **`examples/boilerplate`: Cerbos sube a 0.58.0.** Su binario trae `golang.org/x/net`
  0.63.0 y `go-jose` 4.1.6, así que cierra `CVE-2026-78661` en la imagen del PDP y vacía
  la lista de hallazgos aceptados (`cerbos/.trivyignore`).
- **`examples/boilerplate`: `kin-openapi` sube a v0.152.0.** Cierra nueve avisos de
  seguridad. Solo la usa `oapi-codegen` para generar código, así que ningún binario del
  boilerplate la incluía. El código generado no cambia.

## [0.23.0] — 2026-11-03

### Agregado

- **`docs/STABILITY.md`: política de estabilidad de la API.** Clasifica los
  paquetes (Estable, Experimental, Sin garantía), define qué cuenta
  como cambio que rompe y cómo se depreca, y fija los criterios de la v1.0.
- **`docs/workflow.md`: guía navegable de `workflow`.** Reemplaza los párrafos
  del mapa de paquetes del README, que quedan como un resumen con enlace.
- **`CONTRIBUTING.md` y `docs/adr/`: guía de contribución y decisiones de
  arquitectura.** Documentan el entorno, las suites, el flujo de PR, cómo se
  publica una versión y doce decisiones que hasta ahora estaban repartidas en
  los documentos ODD y en el historial.
- **`workflow`: políticas de join.** `Node.JoinPolicy` declara cómo deciden las
  ramas de un bloque `NodeParallel`: `JoinAllApprove`, `JoinAnyApprove` o
  `JoinCollect`. `Transition.Outcome` registra lo que responde cada rama.
  `all_approve` cierra la ronda con el primer rechazo y `any_approve` con la primera
  aprobación, cancelando en la misma transacción las ramas pendientes y los scopes
  abiertos dentro del bloque. `collect` espera a todas y no tiene veredicto. El evento
  `joined` guarda la política, el veredicto y cada rama, y `Engine.JoinResults` devuelve
  las rondas con el actor y el comentario de cada una. `workflow.JoinRejected` es la
  guarda que enruta por veredicto, y volver atrás abre una ronda nueva en la que todos
  votan de nuevo. `Definition.Validate` exige que cada rama pueda aprobar y rechazar, y que
  un veredicto tenga una ruta guardada de vuelta al split. Una definición sin política no
  cambia.
- **`workflow`: reglas de asignación.** `Node.AssignRule` y el puerto
  `Config.Assignees` asignan un token al entrar a un nodo por cualquier camino salvo
  `Engine.Open`, y una respuesta agrega un evento `assigned`. `workflow.LastActorOf`
  devuelve la última persona que salió de un nodo. El motor no interpreta la regla, así
  que ningún id de persona entra a la `Definition`.

### Migración

- **`workflow/migrations`: `011_workflow_token_outcome.sql`.** Agrega la columna nula
  `workflow_token.outcome`, sin relleno. Debe correr antes de desplegar, porque el
  repositorio la escribe. `CurrentEventSchema` pasa a 5 en todo evento nuevo: un binario
  anterior falla con `ErrUnsupportedEventSchema` al leer esos casos, así que los binarios
  se reemplazan juntos y una falla se corrige hacia adelante. El digest no cambia: el
  `detail` ya está cubierto por la v2. Ver
  [`docs/MIGRATION_GUIDE.md`](docs/MIGRATION_GUIDE.md).

### Cambiado

- **`workflow`: `engine.go` se parte por operación, sin cambios en la API.** La
  documentación del paquete fija qué entra al motor y qué queda en el
  consumidor, y exige que toda operación nueva que mueva tokens se sume al
  random walk.

## [0.22.0] — 2026-11-02

### Agregado

- **`idempotency`: claves de idempotencia para mutaciones (OWASP 17.13).**
  Un reintento con la misma `Idempotency-Key` recibe la respuesta del
  primer pedido en vez de ejecutar la mutación otra vez. Dos capas sobre la
  tabla `idempotency_key` (`idempotency/migrations`, tabla de versión
  `idempotency_db_version`):
  - `idempotency/postgres.Store.Do` corre dentro de la transacción de la
    mutación: la clave, la mutación y su respuesta confirman o se deshacen
    juntas, así que la mutación corre exactamente una vez por clave.
  - `idempotency/httpx.Middleware` envuelve cualquier handler: reserva la
    clave con un plazo, guarda la respuesta y la reproduce con
    `Idempotent-Replayed: true`; responde 409 mientras el primer pedido
    corre y 422 si la clave se usó con otro pedido. Si el proceso cae entre
    el commit del handler y el guardado de la respuesta, un reintento
    después del plazo ejecuta de nuevo.
  Las claves vencen a las 24 h por defecto (`WithTTL`), y
  `Store.DeleteExpired` las borra desde un trabajo del consumidor.
- **`action`: `WithAttemptLogTimeout` y la latencia del registro de
  intentos.** La escritura de la fila de `action_attempt` ocurre después del
  `Handler` y retiene el slot del worker; su tope, antes fijo en 5 s, ahora
  es configurable (un valor `<= 0` deja el de 5 s). El histograma
  `vogel_action_attempt_log_duration_seconds` mide cada escritura, exitosa o
  no, para ver si el registro está frenando a los workers.

## [0.21.0] — 2026-11-01

### Agregado

- **`workflow`: el plazo de entrada queda en la traza.** `Event.DeadlineAt`
  registra, en el `opened` o `moved` que deja un token en un nodo de tarea,
  el plazo que recibió ahí (`Node.Deadline` o `Node.DeadlineRule`); los
  demás eventos lo dejan en `nil`. Reproducir la historia reconstruye así
  también los plazos resueltos por una regla. `CurrentEventSchema` pasa a 4.
- **`workflow`: cursor para `Overdue`.** `OverdueFilter.After` (un
  `OverdueCursor{DeadlineAt, TokenID}`, que `WorkItem.OverdueCursor` arma
  desde el último ítem de una página) lista sólo los tokens que vienen
  después en el orden de `Overdue`. Un token cuyo `Expire` falla siempre se
  queda en la lista; el trabajo periódico que pagina con `After` lo salta y
  sigue con los demás, en vez de recibir la misma página una y otra vez.

### Cambios que rompen

- **La migración `010` es obligatoria antes de desplegar.** Agrega
  `workflow_event.deadline_at` y reemplaza el digest de la cadena por la v2
  (`vogel.workflow_event.v2`), que además cubre `token_id`, `scope_id` y
  `deadline_at`. No hay convivencia con v1: en una base con eventos ya
  encadenados con v1, `VerifyChain` los informaría como rotos.
- **`workflow`: el motor ya no sintetiza el token raíz de un caso abierto
  guardado sin tokens.** Ese camino de compatibilidad, obsoleto desde
  v0.19.0, cubría casos que un binario anterior creaba después de la
  migración `008`. Ahora la lectura falla con el nuevo
  `ErrCaseWithoutTokens` (sin mapear en `workflowhttp`: responde 500), que
  sólo aparece ante un bug o una inserción manual.

### Cambiado

- **`workflow`: `Expire` exige que el plazo ya haya pasado.** Antes aceptaba
  un token cuyo plazo era exactamente ahora, mientras `Overdue` y el filtro
  de vencidos de `Inbox` sólo listan plazos anteriores a ahora. Los tres
  usan ahora el mismo borde: en el instante exacto del plazo, `Expire`
  falla con `ErrNotOverdue`.
- **`workflow`: un `DeadlineRule` en un nodo terminal se ignora**, igual que
  `Deadline`. `Definition.DeadlineRules` ya no lo lista y `Register` no
  exige un resolvedor por él.
- **`workflow/workflowhttp`: `ErrCaseExists` y `ErrNotAssigned` responden
  409** en vez de quedar sin mapear (500). Los dos los provoca el cliente.
- **`workflow.Repository.ListOverdue` respeta `OverdueFilter.After`**:
  quien implemente el puerto por su cuenta debe filtrar por
  `(DeadlineAt, ID)` estrictamente mayor que el cursor.
- **`workflow`: `Definition.Validate` rechaza una `CommentPolicy` en la
  transición de salida de un join**, igual que en las rutas de decisiones y
  splits: el motor la toma solo, así que no hay nada que comentar.

### Corregido

- **`workflow/calendar`: el error del tope de `BusinessDays` nombra el día
  donde empieza la racha sin días hábiles** (antes, el último día examinado,
  casi un año después) y el tope es de 366 días, no 367.

## [0.20.0] — 2026-10-30

### Agregado

- **`workflow`: reasignación administrativa.** `Engine.Reassign`
  (`ReassignInput{CaseID, TokenID, To, Actor, Reason, ExpectedRevision}`)
  pasa un token a otra persona, la tenga alguien o no. `Reason` es
  obligatoria (`ErrReasonRequired`) y `To` no puede ir vacío
  (`ErrInvalidActor`). Agrega un `assigned` con
  `AssignmentDetail{From, To, Reason}` y nunca despacha efectos, así que las
  acciones de entrada del nodo no se repiten. Validar que `To` tenga la
  elegibilidad del nodo sigue siendo tarea del llamador.
- **`workflow`: cambio de plazo.** `Engine.SetDeadline`
  (`SetDeadlineInput{CaseID, TokenID, DeadlineAt, Actor, Reason,
  ExpectedRevision}`, `Reason` obligatoria) reemplaza el plazo de un token
  (`nil` lo quita) y agrega un `deadline_changed` con
  `DeadlineDetail{From, To, Reason}`. También borra la marca de vencido del
  token, para que un plazo extendido pueda vencer otra vez.
- **`workflow`: vencimiento.** `Engine.Expire`
  (`ExpireInput{CaseID, TokenID, Actor}`) exige un actor `ActorSystem`
  (`ErrInvalidActor` si no), falla con `ErrNotOverdue` si el token no tiene
  plazo o todavía no venció, y agrega un `expired` (`ExpiryDetail{DeadlineAt}`)
  una sola vez por plazo: un reintento del planificador recibe
  `ErrAlreadyExpired`. Si el nodo declara `Node.OnExpire` (la acción de una de
  sus transiciones salientes, que no sea un retorno; `Definition.Validate` lo
  comprueba), el token sigue por esa transición en la misma transacción, con
  el actor de sistema y `{"cause":"expired"}` como `Detail` del `moved`, y sus
  efectos se despachan como en `Move`. Sin `OnExpire` el token se queda donde
  está, vencido a la vista.
- **`workflow`: listado de vencidos.** `Engine.Overdue`
  (`OverdueFilter{Tenant, Limit, Before}`) devuelve los tokens activos con un
  plazo anterior a `Before` (por defecto, ahora) que todavía no se marcaron
  como vencidos, el plazo más antiguo primero. El trabajo periódico que llama
  a `Overdue` y luego a `Expire` es del consumidor (por ejemplo, un trabajo
  periódico de River).
- **`workflow`: plazos en días hábiles.** `Node.DeadlineRule` nombra una
  regla que resuelve el puerto nuevo `Config.Deadlines`
  (`DeadlineResolver.Due(ctx, DueInput{Rule, From, Case, Token})`) cuando un
  token entra al nodo. `Definition.Validate` rechaza `Deadline` y
  `DeadlineRule` juntos, y `Engine.Register` rechaza una regla sin resolvedor
  con `ErrUnknownDeadlineRule`. El paquete nuevo `workflow/calendar` trae
  `BusinessDays(n, loc, holidays)`, evaluado siempre en una zona horaria
  explícita, el puerto `Holidays` (los feriados los pone el consumidor) y
  `Rules`, que implementa `DeadlineResolver` por nombre. El resolvedor corre
  dentro de la transacción y no debe llamar a la red.
- **`workflow`: `ExpectedRevision`.** `MoveInput`, `ClaimInput`,
  `ReleaseInput`, `ReassignInput`, `SetDeadlineInput` y `CancelInput` aceptan
  `ExpectedRevision *int64`: si no coincide con la revisión guardada, la
  llamada falla con `ErrConflict` apenas lee el caso, antes de comprobar su
  estado o escribir nada, para que un cliente sin conexión o un formulario
  largo detecte una vista vieja sin volver a leer.
- **`workflow/workflowhttp`.** `Status(err) (status, code, ok)` traduce los
  errores de `workflow` a 404, 409, 422 o 400 con los códigos de
  `httpx/response`; cualquier otro error devuelve `ok = false` (500). Un test
  falla si aparece un `Err*` en `workflow` sin clasificar.
- **`workflow/migrations`: `009_workflow_token_expired.sql`** agrega
  `workflow_token.expired_deadline_at`, nula y sin valor por defecto, así que
  no reescribe la tabla. Se puede aplicar con binarios viejos corriendo.

### Cambiado

- **`workflow`: liberar el token de otra persona exige motivo.**
  `ReleaseWith` falla con `ErrReasonRequired` cuando `Actor.ID` no es quien
  tiene el token y `Reason` está vacía; liberarse uno mismo sigue sin
  exigirlo. El envoltorio obsoleto `Release(ctx, db, caseID, actorID)` no
  lleva motivo, así que ahora sólo libera la asignación del propio `actorID`.
- **`workflow.Repository` agrega `ListOverdue`**, y `Token` el campo
  `ExpiredDeadline`, que `CreateToken`/`UpdateToken` deben guardar. Una
  implementación propia del puerto tiene que sumarlos;
  `workflow/postgres.Repository` ya lo hace.

### Corregido

- **`examples/boilerplate`:** el manejador de procesos traduce los errores
  del motor con `workflowhttp.Status` antes que nada, así que `ErrNoRoute`,
  `ErrGuardRejected` y `ErrReturnNotVisited` responden 409, y
  `ErrCommentRequired`/`ErrCommentNotAllowed` 422, en vez de 500.
  `ErrTokenRequired` pasa de 409 a 422.

## [0.19.0] — 2026-10-30

### Agregado

- **`action`: registro de intentos de cada efecto.** El nuevo conjunto de
  migraciones `action/migrations` (tabla de versión `action_db_version`) crea
  `action_attempt`, de sólo agregado como `audit_log`. Con la opción
  `action.WithAttemptLog(pool)`, `action.Worker` escribe una fila por intento
  después de que el `Handler` termina, en su propia sentencia y fuera del
  trabajo del `Handler`: caso, `seq`, efecto, parte, número de intento,
  conteo de snoozes, id del trabajo de River, inicio y fin, resultado
  (`succeeded`, `retry`, `cancelled`, `snoozed`, `discarded` o
  `unknown_effect`), la clase del error (el tipo Go y el centinela conocido
  que calza, nunca el mensaje, que puede traer datos personales), el
  `request_id`, el `trace_id`, el actor y el resultado del `Handler`. Un
  `Handler` que entra en pánico también deja su fila (`error_class` `panic`).
  River devuelve el número de intento a un trabajo en snooze, así que la
  unicidad es `(job_id, attempt, snooze)`: reescribir el mismo intento
  después de una caída del worker no duplica, y la corrida posterior a un
  snooze tiene su propia fila. Si la escritura falla, el trabajo no falla ni
  se reintenta: se registra en el log y suma en la métrica nueva
  `vogel_action_attempt_log_errors_total`. Sin la opción no se escribe nada.
  `WithLogger`, `WithMetricsRegisterer` y `WithTraceIDs` (con la forma de
  `workflow.Config.TraceIDs`, así que sirve `otel.SampledTraceIDs`)
  configuran el resto.
- **`action`: lectura de intentos.** `action.AttemptRepository`
  (`ListByCase`, `ListByEvent`), implementado por
  `action/postgres.AttemptRepository`, para sumar los intentos a la línea de
  tiempo de un caso.
- **`action`: resultados, clave de idempotencia y actor.**
  `action.RecordResult(ctx, Result{Ref, Digest})` deja en la fila del intento
  una referencia y un digest de lo que produjo el `Handler`;
  `docflow.Generate` registra el id y el sha256 del documento.
  `Run.IdempotencyKey()` devuelve `<caso>/<seq>/<efecto>` (y `/<parte>` en un
  trabajo de fan-out), igual en todos los intentos, para pasarlo a quien el
  `Handler` llama (por ejemplo, como encabezado `Idempotency-Key`);
  `docflow.Generate` la usa como clave de origen, idéntica a la anterior, así
  que ningún `document_record.source_key` cambia. `Args` y `Run` llevan
  `Actor`, el actor estructurado del evento que disparó el efecto (un
  trabajo encolado por la versión anterior lo lee como `ActorUnspecified`
  con el `ActorID`), y `Run.SystemActor()` devuelve
  `{Kind: ActorSystem, ID: "vogel_action:" + Effect, OnBehalfOf: Actor.ID}`
  para que un `Handler` que escribe de vuelta en un caso no le atribuya el
  trabajo del motor a un usuario.
- **`examples/boilerplate`:** monta `action/migrations` en
  `migrationSets()` y el worker usa `action.WithAttemptLog(pool)`.
- **Ramas en paralelo en `workflow` con el modelo de tokens.** Nuevos tipos de
  nodo `NodeParallel` (`"parallel"`, split AND: toma todas sus salidas, sin
  guardas), `NodeInclusive` (`"inclusive"`, split OR: toma cada ruta cuya
  guarda pasa, o la ruta por defecto sin guarda, declarada al final, si
  ninguna pasa) y `NodeJoin` (`"join"`); un split nombra su join en
  `Node.Join`. `Definition.Validate` exige bloques bien anidados: cada split
  nombra un join existente y cada join lo nombra un único split; cada rama
  llega a su propio join sin pasar por un nodo terminal, sin volver a entrar
  al split y sin que se entre a ella desde fuera del bloque; las ramas
  hermanas no comparten nodos; los nodos terminales sólo existen en el ámbito
  raíz; un join tiene una única salida sin guarda; un retorno no cruza el
  borde de un bloque; las compuertas rechazan `Eligible`, `Deadline`,
  `Effects`, `Start` y `Terminal` (sus transiciones sí pueden declarar
  efectos); las rutas que salen de un split no declaran `CommentPolicy`; y no
  hay ciclos formados sólo por compuertas.
- `Token`, `Scope`, `TokenStatus` (`active`, `waiting`, `consumed`,
  `cancelled`) y `ScopeStatus` (`open`, `joined`, `cancelled`, `closed`). El
  scope raíz y el token raíz de un caso comparten el id del caso. Un split
  consume el token que llega, abre un scope con `Expected` igual a los tokens
  que emite y enruta cada uno; un join espera hasta que los tokens en espera
  más los cancelados sumen `Expected`, los consume y sigue con un token nuevo
  en el scope padre. Todo cambio de tokens y scopes se escribe después del
  compare-and-swap de `revision` del caso: dos ramas del mismo caso nunca
  confirman a la vez (la segunda recibe `ErrConflict` y su reintento ve a la
  otra en espera), y un join dispara una sola vez.
- API por token: `MoveInput.TokenID`, `ClaimInput.TokenID`,
  `ReleaseInput.TokenID` (cero = el único token activo), `Engine.Tokens`,
  `Engine.AvailableFor`, `Engine.EligibilityForToken`,
  `Engine.RefreshEligibility` (escribe la elegibilidad de los tokens que la
  `008` materializó sin ella) y los errores `ErrTokenRequired` y
  `ErrTokenNotFound`. `Node.Deadline` se aplica por token
  (`Token.DeadlineAt`) e `InboxFilter.Overdue` lo evalúa por token. Un retorno
  sólo ve el historial del scope del token que se mueve. `FailureInput.TokenID`
  deja el registro de un movimiento rechazado en la rama de ese token (en cero
  queda a nivel de caso, como antes).
- `Engine.Cancel(CancelInput{CaseID, Actor, Reason})` cancela todos los
  tokens activos y en espera (un evento `token_cancelled` cada uno), cierra
  los scopes abiertos y deja el caso en `StatusCancelled` con un evento
  `cancelled`; `Engine.CancelToken` cancela una rama y la cuenta para el join,
  que puede disparar. Ambos exigen `Reason` (`ErrReasonRequired`), y
  `CancelToken` falla con `ErrLastBranch` si dejaría su scope sin ramas vivas.
- `Event.TokenID` y `Event.ScopeID`, y los tipos de evento `split`,
  `waiting`, `joined`, `token_cancelled` y `cancelled` (detalles
  `SplitDetail`, `JoinDetail`, `CancelDetail`). `MoveResult.Joined` informa
  los joins que disparó la llamada, y `Config.JoinCheck` corre dentro de la
  transacción antes de que un join se confirme: un error aborta la llamada
  con `ErrJoinRejected` sin persistir nada, para imponer cómo se combinan los
  datos de las ramas.
- `InboxFilter.Eligibility` filtra en la base por la `(posición, unidad)`
  resuelta que guarda cada token.
- `action.Args.TokenID` y `action.Run.TokenID`: el token del evento que causó
  el efecto. La unicidad de los trabajos no cambia.
- Migración `008_workflow_tokens.sql`: tablas `workflow_scope` y
  `workflow_token`, columnas nulas `workflow_event.token_id`/`scope_id` (los
  eventos previos se leen como el token raíz, sin rellenar filas, así que los
  triggers de la `005` siguen activos; la cadena de la `007` no cubre estas
  columnas), el índice único `uq_workflow_event_joined_once` (un `joined` por
  scope) y un scope y un token raíz por caso existente.
- `examples/boilerplate`: el inbox devuelve un elemento por token, con
  `tokenId`; `claim` acepta `?tokenId=` y `submit` acepta `tokenId` en el
  cuerpo (`SubmitRequest`). El inbox filtra por perfil en la base con
  `InboxFilter.Eligibility`, con una consulta al resolvedor por perfil
  distinto del catálogo: ya no corta la página después de traerla (E-D1) ni
  consulta el resolvedor una vez por caso (E-D2).

### Cambios que rompen

- **`Engine.Inbox` devuelve `[]WorkItem`** (caso y token), uno por token
  activo; `States`, `AssignedTo`, `Unassigned` y `Overdue` se aplican al token
  y la página cuenta tokens. `Repository.ListByEligibility` se reemplaza por
  `ListWorkItems`. El orden sigue siendo el de antes (caso más antiguo
  primero) y, dentro de un caso, los tokens en el orden en que entraron a su
  nodo.
- **`Repository` suma** `CreateScope`, `UpdateScope`, `ListScopes`,
  `CreateToken`, `UpdateToken` y `ListTokens`: un repositorio propio o un fake
  debe implementarlos.
- **`Case.State`, `Case.AssignedTo` y `Case.DeadlineAt` son proyecciones**:
  el nodo y el responsable del único token activo (vacíos mientras un caso
  corre en paralelo) y el plazo activo más próximo.
- **`Status` suma `cancelled`**: quien hace `switch` sobre `Case.Status` debe
  contemplarlo.
- **`CurrentEventSchema` pasa a 3.**
- **La migración `008` es obligatoria antes de desplegar y todos los binarios
  se reemplazan juntos**: un binario anterior mueve el caso sin mover su
  token. Un caso abierto que un binario anterior creó después de la `008`,
  sin tokens, recibe su token raíz al leerse y lo persiste en su siguiente
  escritura; ese camino de compatibilidad está obsoleto y se quita en
  v0.21.0.
- Las definiciones sin splits se comportan como antes y `MoveInput.TokenID`
  puede quedar en cero para ellas.

### Obsoleto

- `action.Run.ActorID`: usar `Run.Actor.ID`. Se mantiene, igual a
  `Actor.ID`.

## [0.18.0] — 2026-10-30

### Cambios que rompen

- **`workflow_event` pasa a ser sólo de agregado.** La migración
  `005_workflow_event_append_only.sql` instala triggers que rechazan
  `UPDATE`, `DELETE` y `TRUNCATE` sobre `workflow_event` con SQLSTATE 23001
  (`restrict_violation`) y un mensaje que empieza con `workflow_event is
  append-only`, igual que `audit_log`. La clave foránea `case_id` pasa de
  `ON DELETE CASCADE` a `ON DELETE RESTRICT`: borrar un caso con eventos
  falla (23503) en vez de borrar su historial; un caso sin eventos se sigue
  pudiendo borrar. Un test que limpiaba estas tablas con `DELETE` o
  `TRUNCATE` debe usar una base nueva por test o hacer rollback de una
  transacción. Una purga por retención es un procedimiento explícito del
  dueño de la tabla, con los triggers deshabilitados dentro de una sola
  transacción (la receta está en la cabecera de la 005); esa transacción
  bloquea todo agregado de eventos mientras dura, así que va en una ventana
  de mantenimiento y por lotes. La 005 es obligatoria antes de desplegar,
  como la 004; agrega la nueva clave foránea `NOT VALID`, sin recorrer la
  tabla, así que no bloquea los agregados mientras se aplica (las filas ya
  cumplían la clave anterior). Quien quiera marcarla como validada puede
  correr después `ALTER TABLE workflow_event VALIDATE CONSTRAINT
  workflow_event_case_id_fkey`, que no bloquea los agregados.
- **`workflow.Repository` suma `ListParticipated(ctx, db, f)`**, que usa
  `Engine.Participated`. Un repositorio propio o un fake de test debe
  implementarla.
- **`workflow/postgres` exige la migración 007**: `AppendEvent` y
  `ListEvents` escriben y leen `prev_digest` y `digest`, así que contra una
  base sin la 007 fallan todos los agregados (`Open`, `Move`, `Claim`,
  `Release`, `RecordFailure`) y todas las lecturas del historial. Aplicar la
  007 antes de arrancar cualquier binario de esta versión; para revertirla,
  volver primero los binarios a la versión anterior y después correr su
  Down.
- **`workflow.Repository` suma `ListEventDigests(ctx, db, caseID)`**, que usa
  `Engine.VerifyChain`, y `AppendEvent` debe completar `e.PrevDigest` y
  `e.Digest` con los valores guardados. Un repositorio propio o un fake de
  test debe implementarlos: encadenar cada evento con el `Digest` del
  `seq - 1` y devolver, por evento, el digest recalculado desde la fila
  actual.
- **`workflow.Repository.Update` recibe `expectedLastSeq`**:
  `Update(ctx, db, c, expectedLastSeq)` es ahora un compare-and-swap sobre
  `revision` y sobre el `last_seq` con el que se leyó el caso. Así un
  `RecordFailure` que tomó un `seq` entre la lectura y la escritura (avanza
  `last_seq` pero no `revision`) hace fallar la escritura con `ErrConflict`
  antes de tocar nada, haya o no transacción. Un repositorio propio o un
  fake de test debe agregar el parámetro y comparar ambos valores.
- **`workflow.Repository` suma `AdvanceLastSeq(ctx, db, id)`**, con la que
  `RecordFailure` toma el siguiente `seq` sin tocar `revision`. Un
  repositorio propio o un fake de test debe implementarla: incrementar sólo
  `last_seq`, bloqueando la fila del caso, y devolver el caso actualizado o
  `ErrCaseNotFound`.
- **Un `seq` ya ocupado en `AppendEvent` es ahora `workflow.ErrConflict`**
  (`workflow/postgres` lo envuelve junto al error de Postgres). Con el
  compare-and-swap de `Update` ya no lo provoca este binario; queda como
  respaldo ante un escritor que no avanza `last_seq`. Un binario anterior a
  esta versión no compara `last_seq` en `Update`: un `RecordFailure`
  concurrente le llega como un error 23505 sin clasificar al agregar el
  evento, con el caso ya actualizado si no corría en una transacción. No
  usar `RecordFailure` hasta reemplazar todos los binarios.
- **`workflow.Repository.AppendEvent` guarda el `Seq` que recibe.** Antes lo
  calculaba en SQL (`MAX(seq) + 1`) y lo sobrescribía; ahora el motor lo
  asigna desde `Case.LastSeq` y un `Seq` ya ocupado falla por
  `UNIQUE (case_id, seq)` en vez de correrse. `Create` y `Update` persisten
  `Case.LastSeq`. Un repositorio propio o un fake de test debe guardar
  `Seq`, `SchemaVersion`, `Detail` y `LastSeq` tal como llegan.
- **Migración `004_workflow_event_metadata.sql` obligatoria antes de
  desplegar, y todos los binarios se reemplazan juntos.** Un binario anterior
  agrega eventos sin avanzar `workflow_case.last_seq`; el siguiente binario
  nuevo calcula un `seq` que choca con `UNIQUE (case_id, seq)` y falla en
  forma visible en vez de corromper el historial. Ese caso queda trabado
  hasta reparar `last_seq`; una vez que no queda ningún binario viejo, se
  repara volviendo a correr el relleno de la 004:
  `UPDATE workflow_case c SET last_seq = COALESCE((SELECT MAX(e.seq) FROM workflow_event e WHERE e.case_id = c.id), 0);`.
  La 004 rellena `last_seq` dentro de la misma transacción que agrega la
  columna, con `workflow_case` bloqueada mientras dura: en una tabla grande,
  aplicarla en una ventana de mantenimiento.
- **`workflow.Repository.GetByExternalID` recibe `tenant`:**
  `GetByExternalID(ctx, db, tenant, domain, externalID)`. Un consumidor de un
  solo tenant pasa `""`. Un repositorio propio o un fake de test debe agregar
  el parámetro, guardar `Case.Tenant` y filtrar por `InboxFilter.Tenant`.
- **`Claim` y `ClaimWith` rechazan un actor sin ID** con `ErrInvalidActor`,
  sin escribir nada. Antes `Claim(ctx, db, id, "")` respondía con éxito,
  dejaba el caso sin asignar y agregaba un `EventAssigned` a nadie, que
  además avanzaba `revision`. `Release` sigue aceptando un actor sin ID.
- **La unicidad de un caso pasa a ser `(tenant, domain, external_id)`.** La
  004 reemplaza `UNIQUE (domain, external_id)` por el índice único
  `uq_workflow_case_tenant_domain_external_id`; los casos existentes quedan
  con `tenant = ''`. Revertir la 004 falla mientras dos tenants compartan un
  mismo `(domain, external_id)`, y borra el tenant, el actor estructurado y
  los ids de correlación ya guardados.

### Agregado

- **`examples/boilerplate`: rechazos registrados.** `process.Service.Submit`
  registra con `Engine.RecordFailure`, en una transacción propia, el `Move`
  rechazado (por ejemplo, una acción que no existe en el estado actual), y
  pasa sus actores como `Actor{Kind: ActorHuman, ID: ...}`. Un formulario
  inválido no es un movimiento rechazado y no se registra.
- **`workflow`: cadena de hashes por caso.** Cada evento agregado después de
  la migración `007_workflow_event_digest.sql` guarda `prev_digest` (el
  `digest` del evento anterior del caso) y `digest`, SHA-256 sobre
  `prev_digest` y todas las columnas guardadas del evento, `schema_version`
  incluida. Los calcula un trigger `BEFORE INSERT` en Postgres, no el motor:
  `detail` es `JSONB` y Postgres lo guarda normalizado, así que sólo un hash
  sobre lo guardado se puede recalcular después. `Event.PrevDigest` y
  `Event.Digest` los exponen. `Engine.VerifyChain(ctx, db, caseID)`
  recalcula la cadena y devuelve un `*ChainBrokenError` (que calza con
  `ErrChainBroken`) con el primer `Seq` alterado, quitado o fuera de lugar.
  Los eventos anteriores a la 007 quedan sin encadenar y el primer evento
  posterior empieza la cadena; no hay relleno, porque la tabla es de sólo
  agregado. La cadena no detecta a quien reescribe filas y recalcula todos
  los digests siguientes, ni el borrado de los últimos eventos, ni a quien
  borra `prev_digest` y `digest` de todos los eventos de un caso (`VerifyChain`
  no lo distingue de un caso anterior a la 007): para eso hay que comparar
  con un `Digest` guardado fuera de la base. Las funciones del trigger
  corren con el `search_path` fijado al schema donde se aplicó la 007 (más
  `pg_temp`), así que un objeto con el mismo nombre en otro schema del
  `search_path` de la sesión no las reemplaza. La 007 cuesta una
  búsqueda por índice y un SHA-256 por evento agregado.
- **`workflow`: casos en los que participó una persona.**
  `Engine.Participated(ctx, db, ParticipationFilter{Tenant, ActorID, Limit,
  Offset})` devuelve los casos distintos en los que `ActorID` aparece como
  actor de algún evento (abiertos o cerrados, asignados a esa persona o no),
  ordenados por su actividad más reciente en cada caso, y pagina con las
  mismas reglas que `Inbox` (`ParticipationFilter.Page`). Un `ActorID` vacío
  falla con `ErrInvalidActor`. La migración
  `006_workflow_event_actor_index.sql` crea el índice
  `idx_workflow_event_actor (actor_id, case_id) INCLUDE (occurred_at) WHERE
  actor_id <> ''` con `CREATE INDEX CONCURRENTLY`, sin bloquear los agregados
  mientras se construye; si falla a mitad de camino deja un índice inválido
  y el reintento falla a propósito: borrarlo (`DROP INDEX CONCURRENTLY
  idx_workflow_event_actor`) y volver a correrla. Como en `Inbox`, un
  `Tenant` vacío abarca todos los tenants: un consumidor con varios tenants
  siempre debe pasarlo.
- **`workflow`: envío de paso.** `MoveInput.Step` (`*StepRecord{StepID,
  FormVersion, PayloadDigest}`): cuando viene, `Move` agrega un
  `EventStepSubmitted` (`step_submitted`) justo antes del `EventMoved`
  humano, en la misma transacción y el mismo bloque de `seq`, con el registro
  como `StepDetail`. El motor nunca ve el formulario, sólo su resumen.
- **`workflow`: registro de movimientos rechazados.**
  `Engine.RecordFailure(ctx, db, FailureInput{CaseID, Actor, Action, Kind,
  Detail})` agrega un `EventNoRoute` (`no_route`) o un `EventFailed`
  (`failed`) con un `FailureDetail{Kind, Detail}`, sin cambiar el estado, la
  asignación ni `revision`. `FailureKind` es `no_route`, `guard_rejected`,
  `conflict`, `validation_failed`, `comment_rejected`, `return_not_visited` o
  `transition_not_found`; `FailureKindOf(err)` lo obtiene de los errores del
  motor (`ErrInvalidActor` es `validation_failed`). El llamador hace
  rollback de la transacción que falló y lo llama en una nueva. Un tipo
  desconocido o un `Detail` que no es un objeto JSON fallan con
  `ErrInvalidFailure` sin escribir nada.
- **`workflow`: versión de esquema y detalle por tipo en cada evento.**
  `Event.SchemaVersion` (el motor escribe `CurrentEventSchema`, 2; las filas
  anteriores se leen como 1) y `Event.Detail`, un objeto JSON (`{}` para los
  tipos sin detalle). `History` completa los valores por defecto de las
  versiones viejas sin reescribir filas y falla con
  `ErrUnsupportedEventSchema` ante una versión más nueva que el binario. Esa
  verificación vive en el motor: `workflow/postgres.Repository.ListEvents`
  devuelve las filas tal como están guardadas, así que quien lo llame
  directamente no recibe ni la verificación ni los valores por defecto.
  `Claim` y `Release` guardan un `AssignmentDetail{From, To, Reason}`: quién
  tenía el caso, quién lo toma y, al liberarlo, por qué.
- **`workflow`: actor estructurado.** `Actor{Kind, ID, ActingAs, OnBehalfOf,
  Via}` con `ActorKind` (`ActorHuman`, `ActorOperator`, `ActorSystem`,
  `ActorAPIClient`, `ActorAnonymous` y `ActorUnspecified`, este último sólo
  para eventos anteriores). `OpenInput.Actor` y `MoveInput.Actor`;
  `ActorID` queda como alias obsoleto: con `Actor.ID` vacío aporta el ID, y
  con `Actor.Kind` también vacío equivale a `Actor{Kind: ActorHuman, ID:
  ActorID}`; un `Kind` explícito se conserva. Un `Actor.ID` distinto del
  `ActorID`, un tipo desconocido o `ActorUnspecified`, o un `ActorSystem` sin
  ID fallan con `ErrInvalidActor` sin escribir nada. `Event.Actor` se lee en
  el historial (los eventos anteriores, como `ActorUnspecified` con el
  `actor_id` guardado) y `Event.ActorID` queda como espejo obsoleto de
  `Actor.ID`. `ActingAs` es la autoridad con la que se actuó (por ejemplo
  `cargo@unidad` y si es titular, subrogante o delegado), que el llamador
  resuelve en el momento del evento.
- **`workflow`: `Engine.ClaimWith(ClaimInput{CaseID, Actor})` y
  `Engine.ReleaseWith(ReleaseInput{CaseID, Actor, Reason})`.** `Claim` y
  `Release` siguen iguales y ahora las envuelven con un actor humano.
- **`workflow`: tenant.** `Case.Tenant` y `OpenInput.Tenant`; cada evento
  copia el tenant del caso en `Event.Tenant`, para que una exportación o una
  política de seguridad por fila no necesiten un join. `InboxFilter.Tenant`
  filtra la bandeja; vacío no filtra, como hasta ahora. El tenant etiqueta y
  filtra, pero no aísla: `Move`, `Claim`, `Release`, `History` y
  `EligibilityFor` leen el caso por ID sin mirar el tenant, así que un
  consumidor con varios tenants debe comprobarlo antes de llamarlos (o usar
  seguridad por fila) y siempre pasar `InboxFilter.Tenant`.
- **`workflow`: ids de correlación en cada evento.** `Event.RequestID` sale
  de `reqctx.RequestIDFromContext(ctx)`; `Event.TraceID` y `Event.SpanID`, de
  `Config.TraceIDs`, el mismo puerto que `postgres.Config.TraceIDs`
  (`otel.SampledTraceIDs` calza). Sin puerto quedan vacíos; `workflow` no
  depende de OpenTelemetry.
- **`workflow`: secuencia expuesta.** `Case.LastSeq` es el `Seq` del último
  evento; el motor asigna los siguientes desde ahí, a través del mismo
  compare-and-swap de `revision`, así que agregar un evento ya no lee el
  historial completo. `Engine.OpenDetailed` y `Engine.MoveDetailed` devuelven
  `MoveResult{Case, Events}` con exactamente los eventos agregados, para que
  el consumidor estampe el `seq` que disparó su propia escritura. `Open` y
  `Move` siguen iguales.
- **`workflow/migrations`: `004_workflow_event_metadata.sql`** agrega
  `workflow_case.last_seq` (rellenada con el `MAX(seq)` de cada caso),
  `workflow_case.tenant`, `workflow_event.schema_version SMALLINT NOT NULL
  DEFAULT 1`, `workflow_event.detail JSONB NOT NULL DEFAULT '{}'`,
  `workflow_event.tenant` y las columnas del actor:
  `actor_kind TEXT NOT NULL DEFAULT 'unspecified'`, `acting_as`,
  `on_behalf_of` y `via_client`, más `request_id`, `trace_id` y `span_id`.

## [0.17.1] — 2026-10-28

### Corregido

- **`httpx/openapi/openapitest`: `SchemaMatchesType` trata `omitzero` como
  opcional.** Antes solo `omitempty` sacaba un campo de `required`, así que un
  campo con `omitzero` (Go 1.24+) hacía fallar el test contra un schema
  correcto.

### Seguridad

- **`github.com/go-jose/go-jose/v4` sube a 4.1.6** (CVE-2026-116587: DoS al
  parsear JWKs con claves RSA), en la librería y en el boilerplate. La imagen
  de Cerbos sigue con 4.1.5 (ni 0.57.0 la actualiza): queda aceptada en
  `examples/boilerplate/cerbos/.trivyignore` hasta el 2026-12-15, con el PDP
  en la red interna sin puertos publicados.
- **El boilerplate pasa a Cerbos 0.57.0**, compilado con Go 1.27.3 y
  `golang.org/x/net` 0.61.0: salen del `.trivyignore` de Cerbos las cuatro
  excepciones de la biblioteca estándar y de `x/net` (CVE-2026-78667,
  CVE-2026-78669, CVE-2026-97031 y CVE-2026-111943). Queda solo la de go-jose.

## [0.17.0] — 2026-10-27

### Agregado

- **`httpx/openapi`: el pegamento de un servidor *contract-first*.** Para un
  servidor generado con `oapi-codegen` (`chi-server` + `strict-server`) cuyas
  rutas se registran a mano en chi: los handlers estrictos devuelven errores
  que llevan su respuesta de vogel (`Fail`, `Respond`, `Invalid`), el
  servidor se cablea con `ResponseErrorHandler` y `RequestErrorHandler`,
  `RequestInContext`/`Request` le dan al handler el request para validar con
  `request.Validator`, `ServeSpec` sirve el YAML tal cual y `Decode` /
  `DecodeJSON[T]` hacen pasar el cuerpo por el chequeo de vogel (400/413/415)
  antes del decodificador generado. El paquete no depende de `oapi-codegen`.
- **`httpx/openapi/openapitest`.** `RoutesMatchSpec` falla si el router y el
  spec no describen las mismas rutas (y si una entrada de `Ignore` ya no
  existe); `SchemaMatchesType[T]` compara un schema con los tags JSON de un
  tipo Go.

### Cambiado

- **El boilerplate sirve su API desde un contrato OpenAPI.**
  `api/openapi.yaml` (3.1) es la fuente de verdad y el servidor se genera con
  `oapi-codegen` v2.8.0, fijado como `tool` (`make generate`; `make lint-api`
  y `make mock-api` lo validan y lo simulan). Las rutas siguen registradas a
  mano con sus guards y `TestSpecAndRouterMatch` las mantiene en sync con el
  contrato. Las rutas de bpms quedan descritas (reemplaza el #148) y su código
  generado se borra con el componente. Las respuestas de todas las rutas no
  cambian. El CI del boilerplate y `check-generated.sh` fallan si el código
  generado no es el que produce `go generate`.

### Cambios que rompen

- **Swagger UI y swaggo del boilerplate.** `SWAGGER_ENABLED` sigue con sus
  reglas (apagado por defecto, rechazado en producción) pero ahora sirve el
  contrato en `/openapi.yaml`; `/swagger/*` ya no existe. Para explorarlo,
  ver el README del boilerplate.

## [0.16.0] — 2026-10-26

### Agregado

- **`request.LogRejection` registra un rechazo de input sin campos.** Emite
  el mismo evento `WARN` `request validation failed` que
  `request.LogValidationFailure`, con el status y el código que se le pasen
  (por ejemplo, 400 `INVALID_JSON`), para un handler que decodifica el cuerpo
  por su cuenta. El boilerplate registra ahora sus propios 400: los cuerpos
  JSON inválidos de las rutas de procesos con `request.LogRejection`, y el
  `offset` fuera de rango de `/audit` y los `FormError` de bpms con
  `request.LogValidationFailure`.

## [0.15.0] — 2026-10-26

### Agregado

- **`request` y `validation` registran cada rechazo de input como evento de
  seguridad.** `request.Validator.WriteErrors`, los cuerpos JSON rechazados
  con 400, 413 o 415 y `validation.Write` emiten un log `WARN`
  `request validation failed` con método, path (sin la query), IP, request
  ID, status, código y, en los 400 por campos, los nombres de los campos que
  fallaron. Nunca incluye el cuerpo, los valores ni los mensajes de error. Va
  a `slog.Default()`, o al logger de `request.WithLogger` /
  `validation.WithLogger`. Un handler que escriba su propio
  `response.ValidationError` puede registrar el mismo evento con
  `request.LogValidationFailure`. Cierra el ítem 11.2 del checklist OWASP.

### Corregido

- **`deploy/verify-images.sh` del boilerplate acepta imágenes de Docker
  Hub con prefijo.** Una imagen como `docker.io/acme/svc:1.2.0` fallaba la
  verificación aunque estuviera firmada, porque Docker guarda su digest con
  el nombre corto (`acme/svc@sha256:...`). Ahora se compara con ese nombre.
- **`IMAGE_VERIFY=off` ya no depende del registry.** Si el pull falla, avisa
  y despliega las imágenes que ya están en el host.

### Cambiado

- **`request.Validator.MaxLen` y `Enum` normalizan a Unicode NFC antes de
  validar.** El mismo texto recibe el mismo resultado aunque el cliente lo
  envíe descompuesto: `José` escrito con `e` + U+0301 (5 runas) ya no supera
  un `MaxLen` de 4, y coincide con la opción `"José"` de un `Enum`.
  - `MaxLen` ahora devuelve la forma NFC (antes, el valor tal cual): quien
    guarde el valor devuelto guarda la forma NFC. Unos pocos caracteres
    excluidos de la composición, como U+0958, se alargan en NFC, así que un
    valor de esos que estaba justo en el límite ahora puede superarlo.
  - `Enum` compara también las opciones en NFC; si coincide, devuelve la
    opción tal como la escribió quien llama, y si no, la forma NFC del valor.
  - Los filtros de `GET /audit` no cambian: siguen acotando y buscando con el
    valor tal como llegó, porque los registros de auditoría se guardan sin
    normalizar.

  Cierra el ítem 4.9 del checklist OWASP.
- **El release del boilerplate firma con `.github/workflows/sign-image.sh`**
  en vez de repetir el paso en cada job, con su test en el CI. El README
  explica paso a paso cómo rotar la clave de firma y cómo volver a una
  versión firmada con la clave anterior.

## [0.14.0] — 2026-10-22

### Cambios que rompen

- **`examples/boilerplate` exige la configuración de BPMS.** El ejemplo trae
  todos los componentes, `bpms` incluido, así que la API y el worker ya no
  arrancan sin `GOTENBERG_URL` ni con un `STORAGE_CONFIGS` que no incluya el
  storage de `BPMS_DOCUMENT_STORAGE` (`documents` por defecto). Un despliegue
  del ejemplo que actualice con su `.env` anterior debe sumar esas variables
  (ver `deploy/env.example`) y un servicio Gotenberg. Los servicios generados
  con `create-vogel-app` no cambian: `bpms` está apagado por defecto.
- **`examples/boilerplate` y `examples/api` sirven sus rutas en `/`.** Se
  quitó el prefijo de versión del router (`/v1` en el boilerplate, `/api/v1`
  en `examples/api`): `/healthz`, `/readyz`, `/livez`, `/swagger/` y
  `/audit` cuelgan de la raíz, y el `basePath` de Swagger es `/`. Versionar
  queda a cargo del proxy inverso (nginx), que publica cada versión de la app
  bajo su propio prefijo. **Migración:** un cliente o un proxy que llamaba a
  `/v1/...` debe apuntar a `/...` (o el proxy debe reescribir su prefijo), y
  un servicio ya generado que quiera seguir el ejemplo cambia su
  `r.Route("/v1", ...)` por `r.Group(...)`, el healthcheck del `Dockerfile`
  y las alertas de Prometheus sobre `path="/v1/healthz"`.
- **El release del boilerplate firma las imágenes con cosign.** Cada job de
  imagen de `.github/workflows/release.yaml` firma el digest publicado con la
  clave de los *secrets* `COSIGN_PRIVATE_KEY` y `COSIGN_PASSWORD`, con la
  versión del release como anotación (`version`) y sin subir la firma al log
  público de Sigstore; sin esos *secrets*, el release falla
  antes de crear los tags. **Migración:** un servicio generado a partir de
  esta versión debe crear el par de claves y los dos *secrets* antes de su
  primer release (ver "Publicar imágenes y CI" en el README del
  boilerplate). Los servicios ya generados tienen su propia copia del
  workflow y no cambian; para firmar sus imágenes deben copiar los pasos de
  firma y crear la clave.

### Agregado

- **Release: atestación de procedencia firmada sobre los SBOM.** El release
  de `vogel` firma con Sigstore (`actions/attest-build-provenance`) una
  atestación sobre `vogel.cdx.json`, `vogel-boilerplate.cdx.json` y
  `SHA256SUMS`; se verifica con
  `gh attestation verify <archivo> --repo Kafeiih/vogel`.
- **Boilerplate: `deploy/verify-images.sh` verifica las firmas antes de
  desplegar.** Baja las imágenes de `deploy/docker-compose.yaml` y verifica
  con cosign y `deploy/cosign.pub`, por el digest recién bajado, cada imagen
  que no está fijada por digest, y exige que la anotación `version` de la
  firma coincida con el tag (un tag movido a una imagen anterior, también
  firmada, se rechaza); si una no tiene firma válida sale con error y no se
  despliega nada. `make deploy` lo corre antes de `docker compose up
  -d`, y el RUNBOOK lo usa al desplegar y al volver atrás. `IMAGE_VERIFY=off`
  baja las imágenes sin verificarlas, con un aviso, para versiones publicadas
  antes de firmar.
- **`docs/security/DEPENDENCIES.md`: criterios para sumar y mantener
  dependencias** (necesidad, identidad, mantenimiento, vulnerabilidades,
  licencia) y cuándo una se considera abandonada. El template de PR los
  enlaza.
- **Boilerplate: dominio de procesos en el componente `bpms`.**
  `create-vogel-app --with bpms` genera un dominio en capas
  (`internal/domain/process`, `internal/application/process`,
  `internal/infrastructure/bpms` y las rutas `/processes`, `/inbox` y
  `/cases`) con el proceso `consulta` ya publicado: definiciones JSON
  versionadas (publicar valida todo y congela la versión; cada caso corre con
  la suya), tipos de campo como plugins con reglas `visibleWhen` en CEL y
  responsables por perfil resueltos en vivo por un puerto `ProfileResolver`,
  con la persona fijada al tomar la tarea. Usa la misma infraestructura del
  boilerplate: el actor es el usuario autenticado, cada ruta pasa por las
  políticas `bpms:process` y `bpms:case` de Cerbos, sus tablas son un conjunto
  de migraciones propio (`bpms_db_version`) y `BPMS_PROFILE_HOLDERS` dice quién
  tiene cada perfil hasta conectar el directorio real.
- **`workflow`: efectos declarativos.** `Node.Effects` (al entrar al nodo) y
  `Transition.Effects` (al tomar la transición o la ruta) nombran efectos que
  el motor **nunca ejecuta**: `Engine.Open` y `Engine.Move` llaman una sola
  vez a `EffectSink.Dispatch`, después de persistir todo, con el caso final y
  exactamente los eventos que esa llamada agregó (en orden de `Seq`: el salto
  humano, los saltos de decisión y el `EventClosed` automático), sobre el
  mismo `db` del llamador; si `Dispatch` falla, el método devuelve el error y
  el llamador debe hacer rollback. `Claim` y `Release` no despachan.
  `WithEffectSink` fija el sink (en cualquier orden respecto de
  `WithDefinitions`, que ahora registra después de aplicar todas las
  opciones); `Engine.Register` rechaza con `ErrUnknownEffect` una definición
  que nombra un efecto que el sink no conoce, o cualquier efecto sin sink.
  `Definition.EffectNames` lista los nombres ordenados y sin repetir, y
  `Definition.Validate` rechaza nombres vacíos o repetidos dentro de un mismo
  nodo o transición, y efectos en un nodo de decisión (van en sus rutas).

- **`document`: documentos PDF generados desde plantillas.** `Template`
  (nombre, versión y cuerpo HTML) se ejecuta con `html/template`, así que todo
  dato interpolado se escapa automáticamente (a diferencia de la sustitución
  sin escapar de SIMPLE). `Service.Generate` renderiza la plantilla, la
  convierte a PDF con un `Renderer` intercambiable, la sube con
  `storage.Storage` (`application/pdf`, clave
  `documents/<dominio>/<caso o external id>/<id>.pdf`) e inserta sus
  metadatos: caso, plantilla y versión, sha256, tamaño y una clave de
  verificación aleatoria y URL-safe para un endpoint público
  (`FindByVerificationKey`); `Get` y `ListByCase` completan las consultas. Si
  el insert falla después de subir, se intenta borrar el objeto y se devuelve
  el error original. `document/gotenberg` es el primer `Renderer` (ruta
  Chromium HTML de Gotenberg por HTTP, con timeout y tamaño de respuesta
  acotados); `document/postgres` y `document/migrations` (tabla de versión
  `document_db_version`) persisten los metadatos en la tabla
  `document_record`. `GenerateInput.SourceKey` identifica a quien pidió el
  documento: con una clave ya conocida, `Generate` devuelve el documento
  guardado sin volver a generarlo, y `ExistsForCase` responde si un caso ya
  tiene un documento de una plantilla. `document/docflow` lo une con el motor
  y con `action`: `Exists` es el guard que impide avanzar sin el documento y
  `Generate` es el handler de un efecto que genera documentos, idempotente por
  `<caso>/<seq>/<efecto>`; una entrada inválida, una plantilla que no compila
  o no se puede ejecutar (`ErrTemplate`), un PDF vacío (`ErrEmptyPDF`) o un
  documento que el `Renderer` rechaza (`ErrRenderRejected`: en
  `document/gotenberg`, un 400, 409 o 422, o un PDF más grande que el límite)
  cancela el trabajo en vez de reintentarlo; un Gotenberg caído, lento,
  saturado o mal configurado (por ejemplo un 401, 403, 404 o 413 de un proxy,
  un WAF o una URL equivocada) se reintenta. El borrado de limpieza después de un insert
  fallido tiene su propio tope (`Config.CleanupTimeout`, `10s` por defecto) y
  su falla se registra con el contexto del llamador. Un dominio o external id igual a `.` o `..` se rechaza, porque
  forma parte de la clave de almacenamiento. La firma electrónica queda
  fuera de alcance: sólo se define la interfaz `Signer`.

- **`action`: los efectos del workflow se ejecutan en segundo plano.**
  `action.Registry` implementa `workflow.EffectSink`: `Dispatch` traduce cada
  evento que agregó `Open` o `Move` a nombres de efecto (los del nodo de
  destino y luego los de la transición o ruta tomada; `EventClosed` no agrega
  nada) y encola un trabajo de River por cada (caso, `seq`, efecto) con
  `worker.Queue.EnqueueTx` en la transacción del llamador, que debe ser el
  mismo `db` con que el motor escribió el caso: un rollback no encola nada y,
  si `db` no es una `pgx.Tx` (aunque haya una transacción en el `ctx`), falla
  con un error que envuelve `pgxtx.ErrNoTx`. Esa comprobación ocurre antes
  de escribir: `EffectSink.CheckDB` se llama al inicio de `Open` y `Move`
  cuando la definición declara efectos, así que un pool como `db` no avanza
  el caso ni pierde sus efectos. Los trabajos son únicos por esa tripleta, así que
  redespachar el mismo evento no los duplica. `action.Worker` (registrado con
  `action.AddWorker`) busca el `Handler` por nombre: sus errores se
  reintentan, `river.JobCancel(err)` falla en forma permanente y un efecto
  desconocido se reintenta con backoff: en un despliegue escalonado, un worker
  de la versión anterior puede tomar el trabajo de un efecto que sólo registra
  la nueva. `NotifyHandler` envía por un
  `notification.Notifier` los mensajes que arma el llamador, validando cada
  uno antes de enviar; con más de un mensaje, el trabajo del efecto encola un
  trabajo por mensaje (`Args.Part`/`Run.Part`), así que un envío fallido
  reintenta sólo ese mensaje y no reenvía los que ya salieron. El efecto `webhook` queda planificado.

- **Boilerplate: componente opcional `bpms`.** `create-vogel-app --with bpms`
  (apagado por defecto; requiere `worker` y `storage`) arma la base BPMS en el
  servicio generado, sin ningún proceso de negocio propio:
  `internal/infrastructure/bpms` construye el `action.Registry` sobre la cola
  de River, el `workflow.Engine` (`workflow/postgres`,
  `WithEffectSink(registry)`) y el `document.Service` (`document/postgres`, el
  storage `BPMS_DOCUMENT_STORAGE` y `document/gotenberg`); la API y el worker
  los construyen desde el mismo `Process`, así que registran los mismos
  efectos, y solo el worker los ejecuta (`action.AddWorker`). `migrate up`
  aplica también `workflow/migrations` (`workflow_db_version`) y
  `document/migrations` (`document_db_version`). Configuración nueva:
  `GOTENBERG_URL` (obligatoria), `GOTENBERG_TIMEOUT` (`30s`, como máximo
  `45s` para terminar dentro del minuto que River le da a un trabajo) y
  `BPMS_DOCUMENT_STORAGE` (`documents`, debe estar en `STORAGE_CONFIGS`).
  Los compose de desarrollo y despliegue suman un servicio Gotenberg
  (`gotenberg/gotenberg:8.38.1-chromium`, fijado por digest), y
  `docs/BPMS.md` explica cómo declarar una `Definition` con efectos,
  registrar guards (`docflow.Exists`) y handlers (`docflow.Generate`,
  `action.NotifyHandler`) y por qué `Open`/`Move` reciben la `pgx.Tx`. Sin
  `bpms` el proyecto generado no cambia.

### Cambiado

- **`examples/boilerplate`: el despliegue usa RDS en producción y una
  plantilla completa por ambiente.** `deploy/env.example` lista toda la
  configuración de un host (base, HTTP, Zitadel, Cerbos y los componentes
  opcionales, con sus valores por defecto). El compose arma los DSN de los
  dos roles a partir de `DB_HOST`, `DB_NAME` y sus contraseñas (cada dato una
  sola vez), con `sslmode=verify-full` y el bundle de la CA de RDS montado en
  los contenedores. El Postgres empaquetado queda
  detrás del profile `bundled-db` para los ambientes que no son producción, y
  el nuevo servicio `db-roles` crea los roles en RDS con el usuario master,
  que ya no necesita ser superusuario. Cada servicio rota sus logs, `api` se
  reinicia solo como el worker (`restart: unless-stopped`) y `API_PORT` elige
  el puerto publicado. **Migración:** en un `deploy/.env`
  existente, agregar `DB_HOST` y `DB_NAME`; con el Postgres empaquetado,
  `DB_HOST=postgres`, `DB_SSLMODE=disable`, `DB_REQUIRE_TLS=false` y
  `COMPOSE_PROFILES=bundled-db`. Todo host baja el bundle de RDS (ver la
  sección 0 del RUNBOOK).
- **`examples/boilerplate`: `deploy/env.example` deja `DB_HOST` vacío**, así
  que compose falla si no se completa en vez de aceptar un host de ejemplo, y
  declara `STORAGE_CONFIGS` en una sola línea: con `bpms`, descomentar otro
  storage ya no queda pisado en silencio por una segunda línea.
- **`examples/boilerplate`: los YAML y los `env.example` no tienen
  comentarios**, salvo los marcadores del generador, las versiones al lado de
  las acciones fijadas por SHA y notas de una línea donde un cambio rompe o
  expone algo.

### Corregido

- **`examples/boilerplate`: publicar dos versiones del mismo proceso a la vez
  responde 409.** `POST /processes` respondía 500 cuando dos publicaciones
  chocaban por el número de versión; ahora la que pierde recibe
  `409 CONFLICT` y se puede reintentar.

## [0.13.2] — 2026-10-20

### Cambiado

- **`examples/boilerplate`: trae `env.example` y el código Go no tiene
  comentarios.** La configuración de desarrollo que el README pegaba dentro
  de una nota ahora es un archivo `env.example` (sin punto inicial, porque
  `create-vogel-app` nunca copia archivos `.env*`), y el arranque rápido corre
  `cp env.example .env`. Los proyectos generados reciben ese archivo con el
  nombre de su base. Del código Go se quitaron los comentarios, salvo los que
  leen las herramientas (anotaciones de swag, marcadores `vogel:component`,
  directivas) y cinco notas de una línea donde un error rompe algo. El
  Swagger generado no cambia.

## [0.13.1] — 2026-10-20

### Corregido

- **`auth/zitadel`: `Config.Issuer` acepta la URL que documenta.** `New` le
  pasaba el valor tal cual a `zitadel.New`, que espera un host y siempre
  antepone `https://`, así que un issuer como
  `https://my-instance.zitadel.cloud` terminaba en
  `https://https://my-instance.zitadel.cloud` y el discovery de OIDC fallaba.
  Ahora una URL `https://` (con puerto opcional) o `http://` (sin TLS, solo
  con un host loopback: `localhost`, `127.0.0.1`, `::1`) se separa en host y
  puerto; un `http://` hacia otro host, una URL con path, query,
  fragment o user info, o con otro esquema, es un error de construcción. Un
  valor sin esquema (`my-instance.zitadel.cloud`) se sigue tratando como antes.

## [0.13.0] — 2026-10-19

### Cambios que rompen

- **`httpx/response`: se quita el campo `trace_id`.** `ErrorResponse` y
  `ValidationErrorResponse` pierden `TraceID`, y las respuestas de error ya no
  incluyen la clave `trace_id`, que llevaba el request ID y no un trace ID de
  OpenTelemetry. Quedó obsoleto en v0.12.0: los clientes deben leer
  `request_id`, que tiene el mismo valor. El código Go que lea o asigne
  `TraceID` deja de compilar.

## [0.12.0] — 2026-10-19

### Agregado

- **`otel`: adaptador de OpenTelemetry.** `Setup(ctx, Config)` exporta trazas
  por OTLP/HTTP (a `<Endpoint>/v1/traces`) con muestreo
  `ParentBased(TraceIDRatioBased)`, 10 % por defecto (`DefaultSampleRatio`),
  e instala el `TracerProvider` y el propagador W3C globales; sin `Endpoint`
  no instala nada. `Provider.Shutdown` vacía lo pendiente. `Middleware` crea un
  span por request (`otelhttp`) nombrado según el patrón de ruta de chi; por
  defecto **no adopta el `traceparent` del cliente** (trace nuevo con un link
  al del cliente, sin su `baggage`), `WithTrustedPropagation()` sí.
  `TraceIDs` encaja en `logger.WithTraceIDs`. No lee variables de entorno:
  pasa explícitas todas las opciones que el SDK tomaría de `OTEL_*` (headers,
  compresión, lotes, límites), y `Config.Headers` exige un endpoint
  `https://`. Es el único paquete que depende del SDK de OpenTelemetry (lo
  verifica el CI). Ver `docs/WIRING.md` §8.
- **Boilerplate: componente `tracing`.** `create-vogel-app` lo incluye por
  defecto (`--without tracing` lo saca). Lee `OTEL_EXPORTER_OTLP_ENDPOINT`,
  `OTEL_SERVICE_NAME` y `OTEL_TRACES_SAMPLER_ARG`, validadas al arrancar, y
  queda apagado sin endpoint. Conecta `otel.Middleware`, `otelpgx`,
  `otelriver`, `otel.Transport` (Zitadel, S3), `otel.Notifier`, los
  `trace_id` en los logs y los exemplars, y vacía las trazas al final del
  apagado, después del servidor HTTP y de la cola.
- **`otel`: `SampledTraceIDs`, `Transport` y `Notifier`.** `SampledTraceIDs`
  es `TraceIDs` solo para spans muestreados, para exemplars. `Transport()`
  encaja en el `WrapTransport` de Zitadel, SendGrid y S3: un span de cliente
  por llamada que manda el `traceparent` pero no el baggage. `Notifier(n)`
  envuelve un notificador (SMTP o SendGrid) con un span `notification.send`
  sin destinatario, remitente, asunto ni texto del error.
- **Exemplars en las métricas.** `httpx/middleware.WithExemplars(fn)` y
  `postgres.Config.TraceIDs` guardan el `trace_id` y el `span_id` del request
  como exemplar en `http_request_duration_seconds`,
  `db_pool_acquire_wait_seconds` y `db_pool_conn_hold_seconds`; el aviso de
  conexión retenida de más también lleva el `trace_id` de quien la pidió.
  Los ejemplos sirven `/metrics` con OpenMetrics, el único formato que
  transporta exemplars.
- **`otel/otelpgx`: tracer de pgx.** `NewTracer()` se enchufa en
  `postgres.Config.Tracer` y crea un span de cliente por consulta, batch (uno
  solo, con un evento por consulta), `COPY FROM` y conexión, con las
  convenciones `db.*` de OpenTelemetry. Guarda el texto SQL, nunca los
  argumentos. Nunca guarda el mensaje de un error, que puede citar el valor
  rechazado: de un error de Postgres guarda el SQLSTATE, de uno de contexto
  su texto fijo y de cualquier otro su tipo (la misma regla que
  `HashSlowQuerySQL`).
- **`otel/otelriver`: tracing de jobs de River.** `NewMiddleware()` se
  enchufa en `worker.WithMiddleware`: crea un span *producer* al encolar y
  deja su `traceparent`/`tracestate` en la metadata del job
  (`vogel_traceparent`, `vogel_tracestate`), y un span *consumer* al trabajar
  que continúa ese trace. Un valor explícito en `InsertOpts.Metadata` gana; el
  baggage no se guarda. Un `river.JobSnooze` queda como evento, no como
  error.
- **`logger`: `WithTraceIDs`.** Recibe una función que lee del contexto el
  `trace_id` y el `span_id` del span activo, y los agrega a cada línea logueada
  con contexto y a lo que fija `WithContext`, con las mismas reglas que
  `request_id`: solo si hay valor y si la línea no lo trae ya. `logger` no
  depende de ninguna librería de tracing; sin la opción, las líneas no
  cambian.
- **`postgres`: `Config.Tracer`, un tracer de pgx extra.** `NewPool` lo
  llama junto al suyo en cada hook que implemente (`pgx.QueryTracer` y,
  opcionalmente, los de batch, `CopyFrom`, prepare, connect, acquire y
  release). Sus `Start` corren antes que los de vogel y sus `End` después, así
  que su span envuelve la línea de consulta lenta, que ahora se loguea con
  `WarnContext` (lleva `request_id` y, con tracing, los IDs del span).
- **`worker`: `WithMiddleware(...)`.** Agrega middlewares de River (de
  inserción, de trabajo o ambos) después del de request ID y antes del de
  métricas, en el orden dado. A diferencia de `WithMetrics`, también se
  instalan en un cliente solo de inserción: un middleware de inserción es como
  el proceso que encola deja su contexto (un trace, por ejemplo) en el job.
- **Clientes salientes instrumentables.** `auth/zitadel.Config`,
  `notification/sendgrid.Config` y `storage/s3.Config` aceptan
  `WrapTransport func(http.RoundTripper) http.RoundTripper`, que envuelve el
  transporte de cada llamada (Zitadel y SendGrid reciben
  `http.DefaultTransport`; S3, el propio cliente del SDK, así que se mantienen
  los límites de vogel y la política de redirects de AWS), y
  `authz/cerbos.Config` acepta `StatsHandler` de gRPC. Sirven
  para trazar esas llamadas (`otelhttp.NewTransport`,
  `otelgrpc.NewClientHandler`); sin ellos nada cambia.
- **`httpx/response`: `request_id` en las respuestas de error.**
  `ErrorResponse` y `ValidationErrorResponse` llevan el request ID también
  bajo `request_id`.

### Obsoleto

- **`httpx/response`: el campo `trace_id`.** Lleva el request ID, no un trace
  ID de OpenTelemetry. Sigue presente con el mismo valor que `request_id`
  durante v0.12.0 y se quita en v0.13.0: los clientes deben leer
  `request_id`.

## [0.11.0] — 2026-10-19

### Cambios que rompen

- **`storage`: `PresignedPutURL` acepta opciones.** La firma pasa a
  `PresignedPutURL(ctx, key, contentType, expiry, opts ...PresignPutOption)`.
  Quien llama no cambia nada, pero un tipo propio que implemente
  `storage.Storage` (un fake de tests, por ejemplo) deja de compilar hasta
  agregar el parámetro variádico.
- **`storage/s3`: la expiración de las URL firmadas tiene un máximo.**
  `Config.MaxPresignExpiry` (por defecto `DefaultMaxPresignExpiry`, 1 h) acota
  `PresignedGetURL` y `PresignedPutURL`: una expiración mayor devuelve
  `storage.ErrPresignExpiryTooLong` en vez de firmarse. `NewS3Storage` falla si
  `PresignExpiry` (o su default implícito de 15 min) supera el máximo, o si el
  máximo supera los 7 días que permite SigV4. Una URL firmada es una credencial que nada
  revoca antes de que expire. Quien hoy firme por más de 1 h debe subir
  `MaxPresignExpiry` o acortar la expiración.

### Agregado

- **`examples/boilerplate`: el CI de los proyectos generados valida las
  reglas de Prometheus.** La plantilla `.github/workflows/ci.yaml` suma el job
  `Prometheus rules`, que corre `promtool check rules` y `promtool test rules`
  sobre `deploy/prometheus/` con la imagen fijada por digest, como el CI de
  vogel.
- **`examples/boilerplate`: el worker sirve `/metrics` y tiene alertas.**
  `cmd/worker` registra `worker.WithMetrics` y el collector del pool, y sirve
  `/metrics` en `WORKER_METRICS_LISTEN_ADDR` (`:9091` por defecto, aparte del
  `:9090` del API); una dirección inválida hace fallar el arranque.
  `deploy/prometheus/alerts.yml` suma `WorkerDown`, `WorkerJobErrorRatioHigh`
  (más del 10% de intentos en `error`/`panic` por `kind`) y `WorkerJobSlowP95`
  (p95 por `kind` sobre 60 s), con tests en `alerts_test.yml`, y el RUNBOOK una
  sección 13 para el worker. Todo queda fuera de un proyecto generado sin
  worker.
- **`httpx/middleware`: buckets configurables para la latencia HTTP.**
  `NewMetrics(reg, WithDurationBuckets(...))` fija los límites de
  `http_request_duration_seconds` (deben ser no vacíos y estrictamente
  crecientes, o `NewMetrics` falla); `DefaultDurationBuckets()` devuelve los de
  siempre, que siguen siendo el valor por defecto. Las llamadas existentes
  siguen compilando.
- **`httpx/middleware`: opciones de `StructuredLogger` para datos del
  cliente.** `remote_addr` y `user_agent` son datos personales bajo reglas
  tipo GDPR. `WithRemoteAddr(RemoteAddrTruncated)` loguea solo la red (/24 en
  IPv4, /48 en IPv6, sin puerto; una dirección que no se puede leer se omite),
  `WithRemoteAddr(RemoteAddrOmitted)` la omite y `WithoutUserAgent()` omite el
  user agent. Sin opciones la línea no cambia y las llamadas existentes
  siguen compilando.
- **`examples/boilerplate`: reglas de Prometheus en `deploy/prometheus/alerts.yml`.**
  Las alertas del RUNBOOK como reglas listas para cargar, más un SLO de
  disponibilidad (99.5% de requests sin 5xx en 30 días) con alertas de
  burn-rate en varias ventanas: rápida (14.4x en 1 h y 6x en 6 h, críticas) y
  lenta (1x en 3 días, ticket). `alerts_test.yml` las prueba con `promtool test
  rules`, y CI valida ambos archivos con `promtool` de una imagen de Prometheus
  fijada por digest.
- **`worker`: `WithMetrics(reg)`.** Registra el histograma
  `river_job_duration_seconds{kind,outcome}` (`outcome`: `success`, `error`,
  `cancel`, `snooze`, `panic`) con un middleware de River que corre después del
  de request ID. Es opcional: sin la opción, o en un cliente sólo de inserción,
  no se instala ni se registra nada; registrar dos veces en el mismo
  `Registerer` reutiliza el colector. El worker del boilerplate la usa y sirve
  `/metrics` en su propia dirección (ver la entrada de `examples/boilerplate`).
- **`worker`: `Config.PollOnly`.** El worker busca jobs consultando cada
  `FetchPollInterval` (1 s por defecto) en vez de usar `LISTEN`/`NOTIFY`, así que
  puede ir detrás de PgBouncer en modo transacción, a costa de esa latencia al
  tomar un job. El boilerplate lo lee de `WORKER_POLL_ONLY`; un valor inválido
  impide arrancar.

- **`pgxtx`: `RequireTx` y `ErrNoTx`.** Para el código que debe correr dentro
  de una transacción: devuelve la transacción del contexto o `ErrNoTx`, en vez
  de caer al pool como `DBFromContext`. Así, olvidar `WithTx` o pasar el
  contexto equivocado es un error y no una segunda conexión tomada en silencio
  fuera de la transacción. `DBFromContext` no cambia.
- **`postgres`: `Config.AcquireTimeout`.** Acota la espera por una conexión del
  pool (vía `AcquireTracer` de pgxpool): con el pool lleno, la operación falla
  dentro del límite con un error que envuelve `context.DeadlineExceeded`, en
  vez de esperar todo el plazo del request. Cero lo desactiva (el
  comportamiento anterior); negativo es un error de `NewPool`.
- **`postgres`: `Config.LeakThreshold`.** Al devolver una conexión retenida más
  que el umbral se registra un WARN con la duración y la función y
  `archivo:línea` que la pidió (el primer frame fuera de pgx, `postgres` y
  `pgxtx`); nunca incluye SQL ni argumentos. Cero lo desactiva.
- **`postgres`: histogramas `db_pool_acquire_wait_seconds` y
  `db_pool_conn_hold_seconds`** (sin labels, de 1 ms a 30 s), exportados por el
  mismo `NewPoolMetricsCollector` para los pools creados con `NewPool`. Dan
  percentiles reales de la espera por conexión, donde antes sólo había un
  acumulado.
- **`examples/boilerplate`: `DB_ACQUIRE_TIMEOUT` (default `3s`) y
  `DB_LEAK_THRESHOLD` (default `10s`).** Un valor inválido, cero o negativo
  impide arrancar y nombra la variable.
- **`storage`: `ErrNotFound`.** `Download` envuelve `storage.ErrNotFound`
  cuando la clave no tiene objeto (`storage/s3` traduce el `NoSuchKey` del SDK),
  así que quien llama distingue un objeto inexistente de una falla transitoria
  sin importar el SDK de AWS. Los demás errores no cambian.
- **`storage`: `WithContentLength(n)` para `PresignedPutURL`.** Firma el tamaño
  exacto del cuerpo: el store rechaza una subida de otro tamaño (verificado con
  un servidor S3 real: 403), así que quien tiene la URL no puede guardar un
  objeto de cualquier tamaño. Un tamaño que no es positivo devuelve
  `storage.ErrInvalidContentLength`: con cero, el SDK de AWS no firmaría ni el
  largo ni el `Content-Type`.

### Cambiado

- **`httpx/middleware`: `Metrics` cuenta los requests que terminan en panic.**
  Con `Recovery` por fuera de `Metrics` (el orden de los ejemplos), un handler
  que hacía panic devolvía 500 pero no aparecía en `http_requests_total` ni en
  los histogramas. Ahora se registra como 500 con su ruta antes de que el
  panic siga hacia `Recovery`. Fuera de un router chi el path es `"unknown"`.
- **`httpx/middleware`: el log de `Recovery` lleva el `request_id`.** Usa
  `ErrorContext`, así el handler de `logger.New` le agrega `request_id` y
  `user_id` como al resto de las líneas del request.
- **`migrate`: la salida de goose es estructurada.** Cada línea usa el
  formato de goose como mensaje y sus valores como `args` (errores y
  duraciones como texto), en vez de un único texto armado con `Sprintf`.
- **`httpx/middleware`: `Recovery` acota el valor del panic.** El log
  `panic recovered` lleva siempre `panic_type` con el tipo Go del valor. Si el
  valor es un error (su `Error()`), un string, un bool o un número, `error` lo
  lleva como texto cortado en 1 KiB (con `error_truncated: true` si se cortó);
  para cualquier otro tipo, como un struct, `error` se omite, porque `fmt`
  imprimiría también sus campos no exportados. Un tipo propio de tipo string,
  bool o numérico sin métodos (un `type sentinel string`, por ejemplo)
  conserva su valor; si tiene métodos (un `String` que tapa un secreto, por
  ejemplo), se loguea solo su tipo. Antes `error` era el
  valor tal cual; ahora es un string o no está.
- **`audit/httpx`: el log de error de `List` ya no incluye la query.** En
  vez de `query` (la query cruda, que puede traer un `actor_id`), la línea
  lleva `filters`: los nombres de los filtros reconocidos que usó el request,
  sin sus valores ni claves desconocidas.
- **`postgres`: el SQL de las consultas lentas se acota.** El WARN
  `slow query detected` corta el texto SQL en 2 KiB (sin partir un carácter
  UTF-8) y en ese caso agrega `sql_truncated: true` y `sql_bytes` con el largo
  real. `Config.HashSlowQuerySQL` (o `WithSlowQuerySQLHash()` en
  `NewSlowQueryTracer`, que ahora acepta opciones variádicas) reemplaza el
  texto por `sql_hash`, un prefijo del SHA-256, para no loguear literales
  escritos dentro del SQL. El hash no tiene sal: quien lea los logs y conozca
  la plantilla puede confirmar un literal de baja entropía probando valores,
  así que la protección real es pasar esos valores como parámetros. Con el
  hash tampoco se loguea el texto del error, que puede citar un valor: un
  error de PostgreSQL va como `error_code` (SQLSTATE) y `error_constraint`, un
  contexto cancelado o vencido conserva su texto fijo y cualquier otro error
  va solo como `error_type`. Sin el hash, el texto del error se corta en
  1 KiB (con `error_truncated: true` si se cortó). Los valores de los
  parámetros nunca se loguean.
- **`auth/zitadel`: se rechaza un `iat` futuro y los algoritmos JWT quedan
  fijados.** Un token cuyo `iat` sea posterior al instante actual más un minuto
  de tolerancia se rechaza con el mismo 401 genérico, aunque `exp - iat` quepa
  en `MaxTokenLifetime` o no haya máximo configurado (aplica también al
  resultado de la introspección). La verificación local de JWT acepta solo
  `RS256`, `ES256` y `PS256`: es el mismo conjunto que zitadel/oidc usa por
  defecto, ahora explícito para que una actualización del SDK no lo amplíe;
  `none` y `HS256` se rechazan (probado).
- **`logger`: los valores de claves sensibles se redactan.** `logger.New` y
  `logger.NewDefault` reemplazan por `"[REDACTED]"` el valor de todo atributo
  cuya clave es sensible (`password`, `token`, `secret`, `authorization`,
  `api_key`, `cookie`, …; la misma lista y las mismas reglas que `audit`, y un
  test falla si se separan), a cualquier profundidad de grupo y también en
  atributos fijados con `With`. Un grupo cuyo nombre es sensible se redacta
  entero. `logger.DefaultRedactedKeys()` expone la lista y
  `logger.WithRedactedKeys(...)` agrega claves; las firmas existentes siguen
  compilando. Un struct o un mapa logueado como un solo atributo no se
  inspecciona. Las líneas sin claves sensibles no cambian (probado byte a
  byte).

- **`examples/api`: los archivos se suben directo al storage con una URL
  firmada.** `PUT /documents/{id}/file`, que recibía los bytes y los reenviaba
  al storage, ya no existe. El flujo nuevo:
  - `POST /documents/{id}/upload-url` con `content_type` y `size` (`415` para
    un tipo no permitido, `400` para un tamaño fuera de 1..25 MiB) devuelve
    una URL de `PUT` de 5 minutos que firma el tipo y el largo exacto, con una
    key nueva por subida (`documents/{id}/uploads/{uuid}`); `expires_at`
    aproxima el vencimiento firmado.
  - `POST /documents/{id}/file` con `{"key": ...}` confirma la subida: lee el
    documento con `SELECT ... FOR UPDATE`, lo deja `pending` y, en la misma
    transacción, encola el job `validate_upload` con 5 intentos como máximo
    (unos 12 minutos con el backoff de River, no semanas). Se valida una
    subida por vez: mientras otra sigue `pending` responde `409` sin encolar
    nada, salvo que lleve más de una hora así (`stalePendingAfter`), en cuyo
    caso la da por abandonada y la reemplaza.
  - `validate_upload` detecta el tipo por el contenido. Lo aceptado se copia a
    una key final, `documents/{id}/file/{uuid}`, que nadie puede firmar para
    `PUT`: reusar la URL de subida ya no reemplaza un archivo validado. Lo no
    permitido se borra, y lo que nunca se subió se rechaza; un objeto
    inexistente se reconoce con `storage.ErrNotFound`, así que el job
    funciona igual con `storage/s3`.
  - Si la confirmación reemplazaba un archivo `ready`, ese archivo queda en la
    fila como anterior y `download-url` lo sigue sirviendo con su tipo
    mientras el nuevo se valida. Un reemplazo aceptado lo retira (un job
    `delete_object` encolado en la misma transacción lo borra, con
    reintentos); uno rechazado lo restaura, auditado como
    `document_restore_file`, así que repetir una confirmación no destruye el
    archivo validado.
  - El veredicto sólo se escribe sobre un archivo `pending`: un reintento del
    job no cambia nada ni audita dos veces, y termina la limpieza que un
    borrado fallido dejó pendiente. Si el job falla en su último intento,
    resuelve el documento como un rechazo y lo registra en el log.
  - `GET /documents/{id}/download-url` firma por 5 minutos (antes 15) y sirve
    el tipo detectado; sin archivo `ready` ni anterior responde `409`.

  La migración `002_add_file_status` agrega `file_status`,
  `file_content_type`, `file_pending_since`, `previous_storage_key` y
  `previous_content_type`; las filas que ya tenían archivo pasan a `ready`.
  El storage falso hace ahora de bucket: sus URL apuntan a
  `FAKE_STORAGE_BASE_URL` (por defecto `http://localhost:<PORT>`) bajo
  `/fake-storage/`, firmadas con HMAC, y rechaza con `403` una firma inválida,
  una URL vencida o un tipo o largo distinto del firmado; limita el total de
  sus objetos en memoria a 256 MiB (`507` al pasarse). Las subidas nunca
  confirmadas no se barren: en producción, una regla de ciclo de vida del
  bucket sobre `documents/*/uploads/`. Ninguna URL firmada se loguea ni se
  audita.
- **`logger`: los métodos `*Context` agregan `request_id` y `user_id` desde
  `reqctx`.** Antes, `InfoContext(ctx, …)` ignoraba el contexto y una línea
  dentro de una request salía sin `request_id` salvo que se usara
  `Logger.WithContext`. Una clave que la línea o el logger ya llevan no se
  repite y gana el valor explícito; fuera de una request no se agrega nada.
  Las líneas que hoy se loguean con contexto pueden ganar esas dos claves.
- **`worker`: el request ID viaja con el job.** `NewRiverQueue` instala un
  middleware de River que copia el request ID del contexto que encola a la
  metadata del job (`vogel_request_id`) y lo devuelve al contexto del worker.
  Los logs del worker y las filas de `audit_log` grabadas con
  `audit.SourceWorker` llevan ahora el `request_id` de la request de origen,
  donde antes quedaba `NULL`. Un `vogel_request_id` puesto a mano en
  `InsertOpts.Metadata` se respeta. River recibe además el logger de la app
  en vez de usar su propio handler de texto, desde `WARN` hacia arriba como
  hasta ahora: sus líneas de info y debug siguen sin salir.
- **`examples/boilerplate`: el logger de la app es también `slog.Default()`.**
  Los binarios `api` y `worker` lo instalan con `slog.SetDefault`, así que los
  jobs que loguean con `slog.InfoContext`, las migraciones de River y las
  librerías que usan `slog.Default()` salen en el mismo formato y con
  `request_id`. Cada línea lleva además `component` (`api` o `worker`) para
  filtrar por binario. `slog.SetDefault` también redirige el paquete `log` de
  la biblioteca estándar: `log.Printf` sale como registro JSON de nivel
  `INFO` en vez de texto plano. Por eso el error con el que termina cada
  binario ya no usa `log.Fatal` sino `slog.Error`, y conserva el nivel
  `ERROR`.
- **`examples/boilerplate`: `STORAGE_<NOMBRE>_PRESIGN_EXPIRY` se valida al
  arrancar.** Antes, un valor que no era una duración se reemplazaba por `15m`
  sin aviso y no había tope. Ahora un valor inválido, cero o negativo, o mayor
  que `1h`, impide arrancar y nombra la variable (`STORAGE_DOCS_PRESIGN_EXPIRY:
  must be at most 1h0m0s, got 2h0m0s`). Un despliegue con un valor así que hoy
  arranca dejará de hacerlo. Los ejemplos de nombres de storage pasan de
  `public`/`private` a `assets`/`documents`: todo bucket es privado y se accede
  con URLs firmadas.

## [0.10.1] — 2026-10-16

### Agregado

- **`examples/boilerplate`: `TestMatrixPolicyMatchesCerbosPolicies`.** Lee
  `cerbos/policies` y falla cuando `matrixPolicy`, el sustituto del PDP con el
  que corre `TestNewRouter_RoleMatrix`, no concede exactamente lo mismo que
  las políticas. También falla ante reglas que `matrixPolicy` no puede
  representar (`condition`, roles derivados, comodines, efectos distintos de
  `EFFECT_ALLOW`). Es parte del componente `cerbos`: `--without cerbos` lo
  quita junto con las políticas.

### Cambiado

- **`examples/boilerplate`: las excepciones de Trivy para Cerbos vencen el
  2026-12-15** (antes, el 2026-11-14). Ninguna versión de Cerbos posterior a
  0.56.0 incluye todavía los arreglos de Go 1.27.2 y `golang.org/x/net`. Un
  proyecto generado con `v0.10.0` tiene su propia copia: debe renovar a mano
  las fechas de `cerbos/.trivyignore`, o su CI de Trivy falla desde el
  2026-11-14.

### Corregido

- **`cmd/create-vogel-app`: lee como máximo 100 000 entradas del tarball.**
  Las entradas que se omiten (fuera de `examples/boilerplate`, enlaces,
  dispositivos) no contaban para ningún límite, así que un tarball con
  millones de entradas vacías dejaba la CLI en un bucle. Ahora cuentan todas;
  el tarball de `v0.10.0` tiene 391.

## [0.10.0] — 2026-10-15

### Agregado

- **`cmd/create-vogel-app`: genera un servicio nuevo desde el boilerplate.**
  `go run github.com/kafeiih/vogel/cmd/create-vogel-app@vX.Y.Z <nombre>`
  descarga el tarball del tag de su propia versión (o usa un checkout local con
  `--from`), pregunta qué componentes opcionales conservar (worker,
  notificaciones, PDP de Cerbos empaquetado, storage S3) y escribe un
  repositorio listo: módulo e imágenes renombrados, sin el `replace` de vogel,
  `go mod tidy`, `git init` y primer commit, y el `gh repo create` para
  subirlo. La extracción rechaza entradas con *path traversal*, rutas absolutas
  y symlinks que escapan del destino, y limita el tamaño. Solo usa la librería
  estándar. El boilerplate marca sus bloques opcionales
  (`vogel:component <nombre> begin|end`, `vogel:only`) y declara componentes y
  reemplazos en `.vogel/template.json`; el CI de vogel genera cada combinación y
  la compila, la prueba y renderiza sus compose. El boilerplate trae además
  plantillas de `.gitignore`, `.golangci.yml`, `.gitleaks.toml`, `dependabot.yml`
  y un `ci.yaml` (lint, tests, govulncheck, gitleaks, Trivy, Cerbos) para el
  repositorio generado.

- **`examples/boilerplate`: plantilla de publicación de imágenes.**
  `.github/workflows/release.yaml` (inerte dentro de `vogel`) publica, en el
  repositorio de un servicio generado y al empujar un tag `vX.Y.Z`,
  `ghcr.io/<owner>/<repo>` (api), `-worker` y `-cerbos` con la versión exacta,
  sin `:latest`, con SBOM y *provenance*, y la de Cerbos solo si pasa el
  *smoke test*; todo o nada: cada job sube su imagen por digest y un job final
  las etiqueta solo si todas salieron bien. Un job por componente para poder
  quitar los que no se usen.
  Un `.dockerignore` propio deja fuera del build `.env`, `secrets/` y las
  claves cuando la copia es la raíz del contexto. El compose de despliegue
  suma el PDP de Cerbos con las políticas horneadas, solo en una red
  `internal` y sin puertos publicados, y el `api` le habla en texto plano
  (`CERBOS_PLAINTEXT=true`) únicamente dentro de esa red.

- **`examples/boilerplate/cerbos/`: políticas de Cerbos versionadas con el
  código.** La política `audit:entry` refleja la matriz de
  `rolematrix_test.go` (`list` solo `admin`; `view` `admin` y `auditor`), con
  su suite de tests. El `Dockerfile` construye el PDP con las políticas
  horneadas y no produce imagen si no compilan o falla un test; corre como
  UID 65532. `make cerbos-test` valida y `make cerbos-smoke` prueba que la
  imagen las sirve (una tienda vacía arranca sana y deniega todo). El Cerbos
  de `make dev-infra` sirve ahora esas políticas con recarga en caliente; antes
  arrancaba vacío y negaba todo chequeo de permisos. El `Makefile` usa
  `-include .env`, así que los targets que no lo necesitan funcionan en una
  copia sin `.env`.

### Cambiado

- **`github.com/prometheus/client_golang` v1.25.0** en el módulo raíz. Sus
  cambios incompatibles están en `api/prometheus/v1`, que `vogel` no usa.
- **`examples/boilerplate`: el compose de despliegue exige `CERBOS_HOST` y
  `CERBOS_PLAINTEXT` en `deploy/.env`** (`docker compose` no arranca sin las
  dos) y trae su propio servicio `cerbos`, del que depende el `api`. Un
  despliegue existente del boilerplate debe sumar el par a su `deploy/.env`:
  `env.example` trae el del PDP empaquetado (`cerbos:3593`, `true`); para un
  PDP externo, su host con `CERBOS_PLAINTEXT=false` y quitar el servicio
  `cerbos` (ver `deploy/RUNBOOK.md`).

## [0.9.0] — 2026-10-15

### Agregado

- **`docs/security/OWASP_CHECKLIST.md`.** Registro de la auditoría de
  `vogel` y sus ejemplos contra la lista de verificación de OWASP: estado de
  cada ítem (PASS, PARTIAL, CONSUMER o N/A) con su evidencia en el código y
  los tests, y las brechas pendientes. Enlazado desde `docs/THREAT_MODEL.md`,
  `SECURITY.md` y el README.

- **`postgres.CheckTLS(dsn)`.** Aplica a un DSN la misma regla de
  `RequireTLS` que `NewPool`, sin conectar, para código que entrega el DSN a
  otra herramienta (p. ej. migraciones). `examples/boilerplate` lo usa en
  `api migrate`, que ahora también respeta `DB_REQUIRE_TLS` (por defecto
  `true`); el compose de despliegue lo fija en `false` también para
  `migrate`, porque el Postgres empaquetado no sirve TLS.

- **`examples/boilerplate`: despliegue endurecido.** El worker tiene
  `HEALTHCHECK`: `worker server` reescribe un archivo de heartbeat en `/tmp`
  cada 10s y el subcomando `worker healthcheck` falla si falta o tiene más de
  30s. En `deploy/docker-compose.yaml`, `migrate`, `grants`, `api` y `worker`
  suman `cap_drop: [ALL]` y `no-new-privileges` al sistema de archivos de solo
  lectura; Postgres conserva solo las capabilities de su entrypoint. Todas las
  imágenes de los compose quedan fijadas por versión exacta y digest
  (`postgres:17.11-alpine3.24`, `cerbos:0.56.0` en lugar de `:latest`).
  `deploy/RUNBOOK.md` documenta la cadencia de parches (Dependabot y Trivy
  semanales) y qué hacer si Trivy falla, y rota las contraseñas de
  `app_migrator`/`app_runtime` con `ALTER ROLE` sin recrear Postgres.
  `docs/THREAT_MODEL.md` §6 lista lo que el servicio consumidor debe
  resolver porque `vogel` no puede imponerlo; `docs/WIRING.md` documenta la
  ranura de usuario de `reqctx`.
- **`examples/boilerplate`: endurecimiento del ejemplo.** Nuevas variables
  de validación de tokens que llenan `zitadel.Config`:
  `ZITADEL_HTTP_TIMEOUT` (10s), `ZITADEL_MAX_TOKEN_LIFETIME` (12h; `0`
  desactiva), `ZITADEL_ALLOWED_AUTHORIZED_PARTIES` y `ZITADEL_INTROSPECTION`
  con `ZITADEL_INTROSPECTION_KEY_FILE` o `_CLIENT_SECRET` y el tamaño y TTL
  de su caché; las combinaciones inválidas hacen fallar el arranque nombrando
  la variable. `vmw.SecurityHeaders` pasa a ser el primer middleware, así los
  401/403/404/429/500/504 también llevan las cabeceras. `GET /v1/audit`
  responde 400 (no 500) a un `offset` mayor que `audit.MaxListOffset`. Los
  probes de salud registran un fallo de la base una vez por causa distinta.
  El ping corre con su propio timeout, desacoplado de la cancelación y del
  plazo del llamador: un cliente que corta la conexión no abre una caída en
  el log, y una base colgada se registra aunque el kubelet cierre la
  conexión al vencer el `timeoutSeconds` del probe.
  `rolematrix_test.go` fija la matriz ruta × rol.
- **`examples/api`: endurecimiento del ejemplo.** `GET /documents` rechaza con
  400 un `offset` mayor que `workflow.MaxListOffset`; `POST /documents` valida
  `title` con `MaxLen(200)` (en caracteres). El `http.Server` fija
  `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout` e `IdleTimeout`
  (`HTTP_*_TIMEOUT`) y `MaxHeaderBytes` de 64 KiB. Un limitador por IP de
  ventana fija (`RATE_LIMIT_REQUESTS`/`RATE_LIMIT_WINDOW`, 300 por minuto)
  protege `/api/v1` y responde 429 con `Retry-After`; es por proceso y de
  ejemplo. `rolematrix_test.go` fija la matriz ruta × rol.
- **`user_id` del usuario autenticado en los logs.** `reqctx` agrega una
  ranura mutable por request (`WithUserSlot`, `SetUserID`,
  `UserIDFromContext`). `httpx/middleware.RequestContext` la instala,
  `Authenticate` la llena con `Principal.UserID` al autenticar (nunca el
  username, los roles ni el token) y `StructuredLogger` la lee al escribir la
  línea de acceso, que ahora incluye `user_id`. Hacía falta una ranura porque
  `StructuredLogger` envuelve a `Authenticate` y nunca ve la request derivada
  que lleva el `Principal`. `logger.Logger.WithContext` también agrega
  `user_id` cuando lo hay. En ambos casos la clave se omite si la request no
  está autenticada; sin `RequestContext` no hay ranura, `SetUserID` no hace
  nada y `Authenticate` funciona igual que antes.

- **`httpx/middleware.WriteAccessErrorFor`.** Variante de `WriteAccessError`
  que recibe el `authz.Resource` y la acción del chequeo por instancia y los
  registra (`resource_kind`, `resource_id`, `action`; nunca `Attr`) en la
  línea de log del 401/403/503, que con `WriteAccessError` quedaban vacíos.
  Mismo mapeo de estados y mismo `false` sin escribir nada para un error que
  no es un centinela de `access`. `WriteAccessError` no cambia;
  `examples/api` (`DocumentHandler.Delete`) usa la nueva variante.
- **`auth/zitadel`: introspección opcional de tokens (`Config.Introspection`
  e `IntrospectionConfig`).** Si se configura, cada token se valida contra el
  endpoint de introspección de Zitadel (RFC 7662, vía el `rs.ResourceServer`
  del SDK y un verificador propio equivalente a su
  `IntrospectionVerificationWithCache`) en lugar de verificar el
  JWT localmente, de modo que un token revocado o una sesión cerrada dejan de
  aceptarse antes de su `exp`. Sin configurar (el valor por defecto) nada
  cambia: sigue la verificación local del JWT. La API se autentica con
  exactamente una credencial: `KeyFile` (el `key.json` de la aplicación,
  perfil JWT) o `ClientSecret` (basic auth con `Config.ClientID`); ninguna o
  ambas hacen fallar el constructor. Discovery y cada introspección usan el
  cliente acotado por `Config.HTTPTimeout`. Los resultados activos se
  cachean en memoria durante `CacheTTL` (constante
  `DefaultIntrospectionCacheTTL`, 30s, sin pasar del `exp` del token) con a
  lo sumo `CacheMaxEntries` entradas (`DefaultIntrospectionCacheMaxEntries`,
  10000, desalojo LRU); la clave es el SHA-256 del token y los resultados
  inactivos no se cachean. Un valor negativo en cualquiera de los dos hace
  fallar el constructor. Compromiso: un token revocado puede seguir
  aceptándose hasta `CacheTTL`. Sobre el resultado corren los mismos
  chequeos (`nbf`, `MaxTokenLifetime`, `AllowedAuthorizedParties`) más que
  `aud` incluya `Config.ClientID`; un token inactivo es un 401 genérico, y
  una introspección fallida (caída, timeout o credenciales de la API
  rechazadas) es `auth.ErrServiceUnavailable` (503). Los misses
  concurrentes del mismo token comparten una sola llamada (`singleflight`
  de `golang.org/x/sync`, ahora dependencia directa, con el SHA-256 del
  token como clave); cada llamador recibe su propia copia del resultado, y
  uno cuyo `ctx` se cancela vuelve de inmediato con ese error (503) sin
  abortar la llamada compartida. No hay caché negativa: cada token
  desconocido distinto sigue costando una llamada, así que una avalancha de
  tokens aleatorios sin autenticar necesita rate limiting delante (p. ej.
  `httprate` por IP real, como el boilerplate).
- **`request`: `Validator.MaxLen(param, value, max)` y el mensaje
  `Messages.TooLong(field, max)`.** Registra un error de validación si el
  valor tiene más de `max` caracteres, contados en runas
  (`utf8.RuneCountInString`) y no en bytes; un valor vacío siempre pasa y el
  valor se devuelve sin cambios. El texto por defecto es
  `<campo> must be at most <max> characters long` y se localiza con
  `WithMessages` como los demás.
- **`audit/httpx`: constante `MaxFilterLength`** (256), el largo máximo de
  los filtros de texto libre de `FiltersFromRequest`.
- **`httpx/middleware`: `RealIP(trusted ...netip.Prefix)` y
  `ParseTrustedProxies`.** Reemplazo del `middleware.RealIP` de chi, que cree
  `X-Forwarded-For`, `X-Real-IP` y `True-Client-IP` de cualquier cliente (un
  cliente directo podía falsificar su IP en `reqctx`, en `audit_log.ip` y en la
  clave del rate limit). Las cabeceras solo se consultan si el par directo
  (`r.RemoteAddr`) está dentro de un prefijo confiable; sin prefijos nunca se
  consultan. `X-Forwarded-For` se recorre de derecha a izquierda saltando los
  proxies confiables y se toma la primera IP no confiable (si todas son
  confiables, la de más a la izquierda); una entrada vacía o inválida detiene
  el recorrido y deja `r.RemoteAddr` sin cambios. `X-Real-IP` se usa solo si no
  hay `X-Forwarded-For`; `True-Client-IP` se ignora siempre. Acepta puertos,
  zonas IPv6 e IPv4 mapeadas en IPv6. `ParseTrustedProxies` convierte una
  lista separada por comas de CIDR o IP sueltas (`/32` o `/128`) en prefijos y
  devuelve error ante cualquier entrada inválida.
- **`examples/boilerplate`: nueva variable `TRUSTED_PROXIES`** (CIDR o IP
  separadas por comas, vacía por defecto). El router monta `vmw.RealIP` con
  esos prefijos en lugar del `middleware.RealIP` de chi; un valor inválido
  hace fallar el arranque. Cambio de comportamiento: detrás de un balanceador,
  hay que declarar sus direcciones en `TRUSTED_PROXIES` o todas las requests
  aparecen con la IP del balanceador.
- **`storage`: `SniffContentType(r, allowed...)` y `ErrContentTypeNotAllowed`.**
  Detecta el tipo de un archivo subido a partir de su contenido (los primeros
  512 bytes, con `http.DetectContentType`) en lugar de confiar en el
  `Content-Type` que declara el cliente, y lo compara con una lista permitida.
  La comparación usa solo el tipo de medio (ignora parámetros como `charset`
  y mayúsculas, vía `mime.ParseMediaType`). Devuelve el tipo detectado y un
  lector con el contenido completo (los bytes leídos incluidos) para pasarlo a
  `Upload`; si el tipo no está permitido, el error envuelve
  `ErrContentTypeNotAllowed`. `examples/api` lo usa en la subida de archivos:
  acepta `application/pdf`, `image/png`, `image/jpeg` y `text/plain`, guarda
  el tipo detectado y responde 415 a cualquier otro contenido, con un mensaje
  que lista los tipos aceptados (armado desde la misma lista que se valida).
- `httpx/response`: constante `CodeUnsupportedMediaType` (`UNSUPPORTED_MEDIA_TYPE`).
- CI: nuevo job `govulncheck` que escanea la raíz y `examples/boilerplate`.
- CI: nuevo workflow `secrets.yaml` que escanea toda la historia de git con
  gitleaks 8.30.1 (binario verificado por SHA-256) en cada push y pull
  request, sin filtros de rutas para que un secreto en documentación también
  se detecte. `.gitleaks.toml` solo exceptúa la clave falsa de SendGrid de
  los tests.
- CI: Dependabot también actualiza los módulos Go de la raíz y de
  `examples/boilerplate` (semanal, un PR agrupado por directorio, prefijo
  `build(deps)`). `govulncheck` solo avisa de vulnerabilidades conocidas y
  alcanzables; Dependabot mantiene las dependencias al día.
- CI: nuevo workflow `release.yaml`. Con cada tag `v*` genera el SBOM
  CycloneDX de la raíz y de `examples/boilerplate` (`cyclonedx-gomod`
  v1.12.0) y lo adjunta, con un `SHA256SUMS`, al release de ese tag (lo crea
  si no existe). Solo el job que publica tiene `contents: write`, y no hace
  checkout ni corre el generador. El README explica cómo descargarlo y
  verificarlo.
- CI: nuevo workflow `trivy.yaml` (push, pull request y semanal) con trivy
  0.75.0 (binario verificado por SHA-256): `trivy config` sobre el repo y
  `trivy image` sobre las imágenes `api` y `worker` construidas desde el
  `Dockerfile` de `examples/boilerplate`; falla con HIGH/CRITICAL
  (`--ignore-unfixed` en las imágenes).
- CI: golangci-lint también corre sobre `examples/boilerplate`, con el
  `.golangci.yml` de la raíz.
- CI: Dependabot también actualiza las imágenes del `Dockerfile` del
  boilerplate y de los compose de `examples/` (ecosistemas `docker` y
  `docker-compose`). `.github/CODEOWNERS` cubre los `go.mod`/`go.sum` de la
  raíz y del boilerplate.
- Documentación de seguridad: `SECURITY.md` (reporte privado de
  vulnerabilidades, versiones con soporte, plazos y alcance),
  `docs/THREAT_MODEL.md` (límites de confianza, datos personales y terceros,
  superficie de ataque, casos de abuso y riesgos residuales),
  `.github/CODEOWNERS` para los paquetes sensibles y una plantilla de PR con
  checklist de seguridad. El runbook del boilerplate suma respaldos con
  simulacro de restauración, rotación de secretos, revocación de tokens y
  comunicación de incidentes.
- **`notification/sendgrid` y `auth/zitadel`: campo opcional
  `Config.HTTPTimeout` y constante `DefaultHTTPTimeout`** en cada paquete
  (30s y 10s respectivamente). Cero usa el valor por defecto; un valor
  negativo hace fallar el constructor.
- **`storage/s3`: campo opcional `Config.ResponseHeaderTimeout` y constante
  `DefaultResponseHeaderTimeout`** (60s). Cero usa el valor por defecto; un
  valor negativo hace fallar el constructor.
- **`auth/zitadel`: campo opcional `Config.MaxTokenLifetime`.** Si es
  positivo, se rechaza (401) todo token cuya vida (`exp - iat`) lo supere, y
  también un token sin `iat` (o sin `exp`), porque su vida no se puede probar.
  Cero (el valor por defecto) desactiva la comprobación; un valor negativo hace
  fallar el constructor. Acota cuánto tiempo sirve un token filtrado aunque el
  emisor esté configurado para emitir tokens de larga duración.
- **`auth/zitadel`: campo opcional `Config.AllowedAuthorizedParties`.** Si
  no está vacío, solo se aceptan tokens cuyo `azp` sea uno de esos client IDs
  (un `azp` ausente o vacío se rechaza). Vacío (el valor por defecto) no
  comprueba `azp`; una entrada vacía hace fallar el constructor.
- **`httpx/middleware`: `RequestID` y constante `RequestIDHeader`
  (`X-Request-Id`).** Reemplazo del `middleware.RequestID` de chi, que adopta
  tal cual el `X-Request-Id` que envíe el cliente (un cliente podía elegir el
  `request_id` de los logs, de `audit_log` y del `trace_id` de los errores,
  colisionar con el de otra request o inyectar contenido en los logs).
  `RequestID` genera siempre el ID en el servidor (16 bytes de `crypto/rand`
  en hexadecimal, 32 caracteres), lo guarda en `reqctx` y en la clave de
  contexto de chi (así `GetReqID` devuelve el mismo valor) y lo escribe en la
  cabecera de respuesta `X-Request-Id`. El valor que envíe el cliente solo se
  conserva como ID de correlación aparte, sin espacios ni caracteres fuera del
  ASCII visible y truncado a 128 bytes.
- **`reqctx`: `WithClientRequestID` y `ClientRequestIDFromContext`**, para el
  ID de correlación enviado por el cliente, separado del ID de request del
  servidor.
- **`authz/cerbos`: `(*Checker).Ping(ctx)`.** Pide `ServerInfo` al PDP (una
  RPC barata que no evalúa políticas) y devuelve un error que nombra el host si
  falla. Como la conexión gRPC es perezosa, `New` no detecta un host erróneo ni
  un modo de transporte que no coincide; `Ping` permite detectarlo al arrancar.

### Cambiado

- **Dependencias del módulo raíz al día**, entre ellas
  `shopspring/decimal` v1.5.0, que rechaza en `NewFromString` los
  exponentes por encima de `decimal.MaxDecodeExponent` (10000) con un error
  sin tipo. `decimalx.Parse` (y por lo tanto `ParseAmount` y `Query`) revisa
  antes el sufijo de exponente, así que un número bien formado como
  `1e100000000` sigue devolviendo `ErrOutOfRange` y no `ErrNotParseable`; la
  entrada malformada sigue en `ErrNotParseable`. Un `decimal.Decimal` con un
  exponente así ya no se obtiene desde JSON ni desde un string: el
  decodificador lo rechaza antes de llegar a `ValidateBounds`. La directiva
  `go` pasa a `1.26.7` (la pide el bump), también en `examples/boilerplate`,
  cuyo `go mod tidy` contra la raíz sube además, entre otras, `river` a
  v0.49.0 y `testcontainers-go` a v0.44.0, y cambia `docker/docker` por los
  módulos `moby/moby`.
- **`examples/boilerplate`: el `Dockerfile` se construye desde la raíz del
  repositorio** (`docker build -f examples/boilerplate/Dockerfile .`), porque
  el `replace` del `go.mod` apunta a `../..`; el compose de despliegue y el
  workflow de Trivy lo construyen así, sin el parche que quitaba
  `go mod download`. El filtro del contexto pasa a un `.dockerignore` en la
  raíz. Una copia del boilerplate sin `replace` construye con
  `--build-arg APP_DIR=.`. `docker-compose.developer.yaml` ya no incluye
  MinIO: `minio/minio` dejó de publicarse en Docker Hub.
- **`examples/boilerplate`: `DB_REQUIRE_TLS` decide el TLS hacia la base, no
  `APP_ENV`.** Vale `true` por defecto en cualquier entorno (antes solo fuera
  de `APP_ENV=development`); el compose de despliegue y el `.env` local la
  ponen en `false` para su Postgres sin TLS. Cambio de comportamiento: un
  despliegue propio con `APP_ENV=development` y `sslmode=disable` debe definir
  `DB_REQUIRE_TLS=false` o deja de arrancar. `SWAGGER_ENABLED` y las nuevas
  variables booleanas rechazan un valor que no sea `true`/`false` en vez de
  usar el default, y el rechazo de Swagger en producción usa
  `Config.IsProduction`.
- Dependencias: `google.golang.org/grpc` v1.83.1 → v1.83.2 (CVE-2026-84445,
  HIGH, detectada por el escaneo de Trivy sobre los binarios del boilerplate),
  en el módulo raíz y en `examples/boilerplate`.
- **`logger.New` y `logger.NewDefault` emiten el timestamp en UTC.** Un
  `ReplaceAttr` convierte el atributo `time` de cada registro a UTC, sin
  importar la zona horaria del host, para que las líneas de servicios en zonas
  distintas se ordenen y correlacionen sin aritmética de offsets. Los
  `time.Time` que el llamador registra como atributos con otra clave
  conservan su zona. Cambio de comportamiento: antes el timestamp salía en la
  zona local del host.

- **`authz/cerbos`: cada llamada al PDP tiene un plazo propio
  (`Config.CallTimeout`, constante `DefaultCallTimeout`, 2s).** `IsAllowed`
  envuelve el `ctx` del llamador en `context.WithTimeout`, así que un PDP que
  acepta la conexión y nunca responde ya no cuelga la request: la llamada
  falla con un error, que `access.Guard` y `RequirePermission` convierten en
  503 como cualquier otra caída del PDP. Un plazo más corto en el `ctx` sigue
  ganando. `Ping` aplica `CallTimeout` solo cuando el `ctx` no trae plazo; si
  lo trae, respeta ese plazo aunque sea más largo, para que una sonda de
  arranque pueda esperar a que el PDP levante. El valor cero usa el valor por
  defecto y uno negativo hace fallar `New`. Cambio de comportamiento: antes
  la llamada esperaba indefinidamente al `ctx` del llamador.
- **`audit/httpx.FiltersFromRequest` rechaza filtros de texto libre
  demasiado largos.** `actor_id`, `resource_type`, `operation_name`,
  `aggregate_type` y `aggregate_id` de más de `MaxFilterLength` (256)
  caracteres registran un error de validación, y `Handler.List` responde 400
  sin consultar el repositorio. Antes se pasaban tal cual a la consulta.
- **`httpx/middleware.SecurityHeaders` agrega aislamiento entre orígenes y
  `Cache-Control: private, no-store`.** Ahora envía
  `Cross-Origin-Opener-Policy: same-origin` y
  `Cross-Origin-Resource-Policy: same-origin`, y `Cache-Control` pasa de
  `no-store` a `private, no-store` para que ninguna caché compartida conserve
  la respuesta. Cambio de comportamiento: CORP `same-origin` hace que el
  navegador bloquee el uso embebido de las respuestas desde otro origen
  (`<img>`, `<script>`, `fetch` en modo `no-cors`); quien sirva recursos
  públicos a otros orígenes puede cambiar `Cross-Origin-Resource-Policy` (por
  ejemplo a `cross-origin`) en ese handler, igual que ya podía cambiar
  `Cache-Control`, porque todas las cabeceras se fijan antes de llamar al
  handler.
- **`httpx/middleware.StructuredLogger` registra el ID de correlación del
  cliente.** Si la request trae uno (`reqctx.ClientRequestIDFromContext`, que
  `RequestID` guarda saneado), el log de acceso lo incluye bajo
  `client_request_id`, separado del `request_id` generado por el servidor; sin
  él, la clave se omite.
- **`examples/boilerplate`: el arranque de la API falla si el PDP de Cerbos
  no responde.** Tras construir el checker se hace un `Ping` (cada intento
  acotado a 5s) que se reintenta con backoff exponencial (desde 500ms, máximo
  4s entre intentos) durante hasta 30s, para tolerar un PDP que tarda en
  levantar (orden de arranque de contenedores, un rollout de Cerbos). Si
  sigue sin responder, el arranque termina con un error que nombra el host,
  el modo (TLS o plaintext) y `CERBOS_PLAINTEXT`. Antes un despliegue que nunca definió
  `CERBOS_TLS` (y por eso usaba plaintext) arrancaba bien con el nuevo
  default TLS y respondía 503 en cada autorización.
- **`httpx/middleware.RequestContext` prefiere el ID de `RequestID`.** Toma
  el ID de request ya guardado en `reqctx` y solo si no hay ninguno recurre
  al `GetReqID` de chi, de modo que quien siga montando el
  `middleware.RequestID` de chi no ve cambios.
- **`httpx/middleware`: los logs de fallo de autenticación llevan contexto de
  la request.** `Authenticate` registra ahora `method`, `path`, `ip` y
  `request_id` (los dos últimos desde `reqctx`) junto al error, nunca el
  token. `RequireAccess`/`WriteAccessError` registran en nivel Warn la rama
  `access.ErrUnauthenticated` (antes respondía 401 sin dejar rastro) con los
  mismos campos que la denegación 403.
- **`examples/api` y `examples/boilerplate`: montan `vmw.RequestID`** en lugar
  del `middleware.RequestID` de chi.
- **`auth/zitadel`: el autenticador comprueba `azp` y `nbf` además de lo que
  verifica el SDK.** El verificador local de zitadel-go (`oauth.WithJWT`)
  comprueba firma, `iss`, `aud` y `exp`, pero no `azp` ni `nbf`. Ahora, tras
  aceptar el SDK el token, se rechaza (401, con el mismo mensaje genérico de
  siempre) un token cuyo `azp` no sea un string, un token cuyo `azp` falte, esté
  vacío o no figure en `Config.AllowedAuthorizedParties` cuando esa lista está
  configurada, y un token cuyo `nbf` sea posterior al instante actual más un
  margen de un minuto para el desfase de relojes. Sin
  `AllowedAuthorizedParties` el valor de `azp` no se compara con nada: en un
  access token `azp` es el cliente que lo pidió (en el montaje habitual, la app
  frontend), no esta API, así que exigir `azp == Config.ClientID` rechazaría
  todas esas peticiones.
- **`audit/postgres` y `workflow/postgres`: los listados acotan `Limit` y
  rechazan un `Offset` excesivo.** Antes `Repository.List` (audit) y
  `Repository.ListByEligibility` (workflow) pasaban cualquier `Limit` y
  `Offset` a Postgres (solo `audit/httpx` topaba `limit` en 100), y como
  Postgres lee y descarta cada fila saltada, un `offset` enorme forzaba un
  recorrido de toda la tabla. Ahora ambos paquetes de dominio exportan
  `DefaultListLimit` (20), `MaxListLimit` (1000), `MaxListOffset` (100000),
  `ErrOffsetOutOfRange` y el método `Page()` en `audit.Filters` y
  `workflow.InboxFilter`, que los repositorios usan: un `Limit` `<= 0` usa
  20, uno mayor que 1000 se recorta a 1000, y un `Offset` negativo o mayor
  que 100000 devuelve un error que envuelve `ErrOffsetOutOfRange` sin
  consultar la base. **Cambio de comportamiento** para quien pedía más de
  1000 filas por página (recibe 1000) o paginaba más allá de 100000 filas
  (recibe el error; conviene acotar por filtros, p. ej. rango de fechas).
  `audit/httpx`: `Handler.List` responde 400 `VALIDATION_ERROR` con
  `field: "offset"` ante ese error, con el nuevo mensaje configurable
  `Messages.InvalidOffset`. `examples/api` rechaza con 400 un `offset` mayor
  que `workflow.MaxListOffset` en el inbox antes de consultar.
- **`request`: `JSON`, `JSONWithLimit` y `JSONOptional` exigen un `Content-Type`
  JSON.** Antes decodificaban cualquier cuerpo sin mirar la cabecera. Ahora
  aceptan `application/json` y cualquier `application/*+json` (con parámetros
  como `charset`); cualquier otro tipo, o la cabecera ausente, responde HTTP
  415 con el nuevo código `response.CodeUnsupportedMediaType`
  (`UNSUPPORTED_MEDIA_TYPE`) y el nuevo mensaje `Messages.UnsupportedMediaType`
  (por defecto `Content-Type must be application/json or application/*+json`,
  que le dice al cliente qué se acepta).
  `JSONOptional` conserva su semántica: un cuerpo vacío sin cabecera sigue
  devolviendo `nil`; un cuerpo no vacío sin cabecera, o una cabecera no JSON,
  es 415, salvo que el cuerpo sin cabecera supere el límite de bytes
  (por ejemplo, solo espacios en blanco más allá del límite), que es 413 como
  con cabecera. Cambio de comportamiento para consumidores cuyos clientes no envían
  la cabecera: la opción `request.AllowAnyContentType()` en `request.New`
  desactiva el chequeo para ese `Decoder`. Es la única forma de desactivarlo:
  las funciones a nivel de paquete siguen siendo estrictas a propósito y no
  tienen interruptor.
- **`request`: el cuerpo debe contener exactamente un valor JSON.** Un segundo
  valor o cualquier byte distinto de espacio en blanco tras el primero
  (`{"a":1} {"b":2}`, `{"a":1}garbage`) responde HTTP 400 `INVALID_JSON` con el
  nuevo mensaje `Messages.TrailingData`. Antes el resto del cuerpo se ignoraba
  en silencio. Este chequeo no tiene opción de desactivación. Si la lectura
  del cuerpo falla después del primer valor (por ejemplo, se corta la
  conexión), no se informa como datos sobrantes: responde como cualquier otro
  error de lectura del cuerpo (HTTP 400 `INVALID_JSON` con
  `Messages.InvalidBody`, o 413 si se superó el límite) y se devuelve el error
  de lectura.
- **`config`: el error de `ValidURL` ya no incluye el valor.** Antes citaba la
  URL completa (y el error de `url.Parse`, que también la cita), así que una
  URL con credenciales, como el DSN de una base de datos, dejaba la contraseña
  en el log de arranque. Ahora el mensaje nombra la variable y un motivo fijo
  que no contiene ninguna parte del valor, para poder diagnosticar sin verlo:
  `must be a well-formed URL` (`url.Parse` la rechazó), `missing scheme`,
  `missing "//" before the host` (un `host:puerto` sin esquema, que
  `url.Parse` lee como `esquema:opaco`) o `missing host`. Cambio de
  comportamiento: el error ya no envuelve el `*url.Error` de `url.Parse`, así
  que `errors.As` sobre él deja de encontrarlo.
- **`notification`: `Message.Validate` exige que `To` y `From` sean una
  dirección válida.** Antes solo comprobaba que no estuvieran vacíos. Ahora
  cada uno debe ser una única dirección RFC 5322 según `net/mail.ParseAddress`,
  sola (`a@b.cl`) o con nombre (`Nombre <a@b.cl>`); se rechazan listas de
  varias direcciones y cualquier CR/LF, que permitiría inyectar cabeceras. El
  error nombra el campo pero no la dirección. `notification/sendgrid` separa
  el nombre de la dirección antes de llamar a la API (antes enviaba
  `Nombre <a@b.cl>` entero como dirección). Cambio de comportamiento: un
  mensaje con una dirección mal formada que antes llegaba al proveedor ahora
  falla en `Validate`.
- **`notification`: `Message.From` es opcional y el `defaultFrom` de los
  adaptadores por fin se aplica.** `smtp.NewSMTPNotifier` y
  `sendgrid.NewSendGridNotifier` reciben un `defaultFrom` para usar cuando el
  mensaje no trae `From`, pero `Send` llamaba antes a `Validate`, que
  rechazaba un `From` vacío, así que ese valor por defecto nunca se usaba.
  Ahora `Validate` acepta `From` vacío (si viene, sigue teniendo que ser una
  dirección válida) y `Send` usa `msg.From` o, si está vacío, `defaultFrom`;
  si ambos están vacíos, `Send` falla sin contactar al proveedor. Los
  constructores validan `defaultFrom` con `net/mail.ParseAddress` y devuelven
  error si es inválido (vacío sigue permitido), para que una configuración
  mala falle al arrancar. Los errores de los adaptadores ya no incluyen la
  dirección: antes `notification/smtp` citaba `From` y `To` en el mensaje.
- **`examples/boilerplate`: `api server` ya no aplica migraciones.** Antes
  `server` (y el binario sin argumentos) corría `migrate.Up` de todos los
  conjuntos al arrancar, lo que obligaba al rol que sirve a ser dueño de las
  tablas y le permitía deshabilitar los triggers append-only de `audit_log`.
  Ahora el arranque sigue las fases de Zitadel: `api migrate up` aplica las
  migraciones (con `DB_URL`, idealmente un rol migrador), `api server` solo
  sirve, y el nuevo `api start-from-migrate` migra y luego sirve, igual que
  el `server` anterior. `make dev` usa `start-from-migrate` y el compose de
  despliegue agrega un servicio `migrate` de una sola ejecución del que
  depende `api` (`service_completed_successfully`). Cambio de
  comportamiento: quien arranque con `server` debe correr `migrate up` antes
  de desplegar, o usar `start-from-migrate` en desarrollo.
- **`examples/boilerplate`: el worker ya no migra River al arrancar.** Antes
  `cmd/worker` corría `worker.EnsureSchema` y `queue.Migrate` en cada
  arranque, lo que exigía permiso `CREATE` al rol del worker y hacía migrar a
  cada réplica. Ahora `worker server` (y el binario sin argumentos) solo
  procesa jobs; `api migrate up` (y `api start-from-migrate`) crean el
  esquema `WORKER_SCHEMA` y aplican las migraciones de River, y el nuevo
  `worker start-from-migrate` migra River y luego procesa jobs, como el
  worker anterior. `api migrate down` nunca revierte River y `api migrate
  status` no lo lista. `make worker` usa `start-from-migrate` y en el compose
  de despliegue `worker` también espera al servicio `migrate`. Cambio de
  comportamiento: un worker desplegado sin correr antes `api migrate up`
  falla al arrancar si las tablas de River no existen.
- **`examples/api`: `POST /documents` ya no acepta `owner_id`.** Antes el
  dueño del documento venía del cuerpo de la request, así que cualquier
  usuario con permiso de escritura podía crear un documento a nombre de otro
  y darle el permiso de borrado reservado al dueño. Ahora el dueño es siempre
  el principal autenticado (`auth.FromContext`); sin principal la respuesta
  es 401. Cambio de comportamiento: como `request.JSON` rechaza campos
  desconocidos, un cuerpo que todavía envía `owner_id` recibe 400 en vez de
  ignorarse.
- **`httpx/middleware`: `SecurityHeaders` añade `Cache-Control: no-store` y
  `Pragma: no-cache`.** Las respuestas de una API autenticada son por usuario
  y no deben quedar en la caché del navegador ni de un proxy intermedio. Las
  cabeceras se fijan antes de llamar al siguiente handler, así que un handler
  que sirve contenido realmente cacheable (un recurso público, un esquema
  versionado) puede sobreescribir `Cache-Control` y borrar `Pragma` antes de
  escribir su respuesta.
- **`httpx/middleware`: `RequireAccess` y `WriteAccessError` registran cada
  denegación (403) en nivel `Warn`.** Antes el 403 era silencioso; solo el 503
  se logueaba. La línea `authorization denied` lleva `user_id`,
  `resource_kind`, `resource_id` (el parámetro `id` de la ruta o `*` cuando no
  hay), `action`, `method`, `path` y `request_id` (el que `RequestContext`
  pone en `reqctx`; vacío si ese middleware no está montado). No incluye el
  token ni ninguna cabecera. Desde `WriteAccessError` (dentro de un handler)
  `resource_kind`, `resource_id` y `action` van vacíos. El 401 sigue sin
  loguearse.
- **Versión mínima de Go: 1.26.** Corregir las vulnerabilidades alcanzables
  GO-2026-6603/6610/6611/6612/6617 exige `golang.org/x/net` v0.60.0, que
  declara `go 1.26.0` (igual que `x/text` v0.42.0 y `x/crypto` v0.57.0). No
  existe una versión corregida que conserve 1.25. Los consumidores necesitan
  Go 1.26 o superior, o `GOTOOLCHAIN` con descarga automática.
- Dependencias: `golang.org/x/net` v0.57.0 → v0.60.0, `google.golang.org/grpc`
  v1.83.0 → v1.83.1 (GO-2026-6348, alcanzable desde `authz/cerbos` y
  `notification/sendgrid`) y `github.com/go-chi/chi/v5` v5.2.3 → v5.3.2
  (GO-2026-5774/5775/5777 en `middleware.RealIP`). Nota: chi v5.3.2 sigue
  confiando en `X-Forwarded-For`, `X-Real-IP` y `True-Client-IP` de cualquier
  cliente; solo valida que el valor sea una IP. Montar `RealIP` únicamente
  detrás de un proxy confiable.
- **`storage`: `Storage.PresignedGetURL` acepta opciones variádicas
  (`...PresignGetOption`).** La firma del puerto cambia: toda implementación
  propia (fakes de test incluidos) debe añadir el parámetro
  `opts ...storage.PresignGetOption`; los llamadores existentes compilan sin
  cambios. Nuevas en `storage`: `PresignGetOptions`, `ApplyPresignGetOptions`
  (aplica los valores por defecto; los adaptadores deben usarla),
  `WithContentDisposition`, `AsAttachment` (construye
  `attachment; filename="<nombre>"` eliminando caracteres de control, incluidos
  CR, LF y tabulador, caracteres de formato Unicode como los que invierten la
  dirección del texto, separadores de línea, comillas y barras invertidas; con
  nombre vacío queda `attachment`. Un nombre con caracteres no ASCII se envía
  además como `filename*=UTF-8''<nombre codificado>` según RFC 5987, con un
  `filename` de respaldo donde cada carácter no ASCII pasa a `_`; el valor de
  la cabecera siempre es ASCII imprimible) y `WithResponseContentType`.
  `examples/api`: el presigner falso respeta el contrato de `expiry` (un valor
  `<= 0` usa un valor por defecto de 15m, como `storage/s3`).
- **`storage/s3`: las URL de descarga prefirmadas sirven el objeto como
  `attachment` por defecto.** `PresignedGetURL` fija
  `response-content-disposition=attachment` (firmado en la URL, no se puede
  quitar) y, con `WithResponseContentType`, `response-content-type`. Antes el
  navegador renderizaba un HTML o SVG subido en el origen del bucket. Cambio de
  comportamiento: quien necesite renderizado en línea pasa
  `storage.WithContentDisposition("inline")` explícitamente.
- **`storage`: las URL de descarga prefirmadas sirven
  `application/octet-stream` por defecto.** `ApplyPresignGetOptions` fija
  `ContentType` en la nueva constante `storage.DefaultResponseContentType`
  salvo que se pase `WithResponseContentType` con un valor no vacío, y
  `storage/s3` siempre firma `response-content-type`. Antes, sin esa opción,
  se servía el tipo guardado, que normalmente venía del cliente que subió el
  archivo. Junto con `attachment` por defecto, el navegador nunca renderiza
  en línea un objeto subido salvo que el consumidor lo pida. **Cambio de
  comportamiento**: quien dependía del tipo guardado pasa
  `WithResponseContentType` con un tipo verificado (p. ej. el que detectó
  `SniffContentType` al subir). `PresignGetOptions.ContentType` ya no queda
  vacío tras `ApplyPresignGetOptions`.
- **`storage/s3`: `Config.PresignExpiry` se respeta.** Se declaraba pero nada lo
  leía. Ahora `PresignedGetURL` y `PresignedPutURL` lo usan cuando el `expiry`
  de la llamada es `<= 0` (nueva constante `DefaultPresignExpiry` = 15m cuando
  tampoco está configurado). Un `expiry` positivo sigue mandando.
- **`audit`: `Recorder.Record` redacta valores sensibles antes de persistir.**
  Antes `audit_log` guardaba contraseñas, tokens y secretos tal como llegaban
  en `InputPayload`, los snapshots y `ChangedFields`. Ahora el valor de toda
  clave que coincide con la lista de denegación (`password`, `passwd`,
  `token`, `secret`, `authorization`, `api_key`, `private_key`, `credential`,
  `cookie`) se reemplaza por
  `audit.RedactedValue` (`[REDACTED]`) en los cuatro campos y a cualquier
  profundidad (mapas, slices y structs, estos en su forma JSON); la clave se
  conserva y un `nil` sigue siendo `nil`. En `ChangedFields` el nombre del
  campo se mantiene y se redactan `old` y `new` por separado. La coincidencia
  ignora mayúsculas, `_`, `-`, `.` y espacios, y es por subcadena
  (`access_token`, `refreshToken`, `client_secret`, `X-Api-Key` y
  `Set-Cookie` quedan cubiertas, y `credential` cubre `credentials`; también
  `token_count`, a propósito). `session` queda fuera a propósito porque
  redactaría `session_id` y contadores; se agrega con
  `WithRedactedKeys("session")`. La redacción falla cerrada: si un payload
  no se puede redactar (un mapa o slice que se contiene a sí mismo, un
  anidamiento de más de 1000 niveles, o un valor que `encoding/json` no
  codifica, como un canal, una función o un `NaN`),
  `Record` devuelve un error que envuelve `audit.ErrUnredactable` y no
  persiste nada; el valor de una clave sensible se reemplaza sin inspeccionarlo,
  así que nunca provoca ese error. Los
  mapas del llamador no se modifican. `NewRecorder` acepta opciones variádicas
  (`...RecorderOption`), así que los llamadores existentes compilan sin
  cambios: `WithRedactedKeys` amplía la lista y `WithRedactor` instala un
  hook propio (`audit.Redactor`). El valor que devuelve un hook no se guarda
  tal cual: se normaliza a su forma JSON y se recorre igual que el original,
  así que una clave de la lista de denegación dentro del reemplazo también se
  redacta y uno que no se puede redactar hace fallar `Record` con
  `audit.ErrUnredactable`. Dos slices que comparten el arreglo subyacente con
  distinta longitud (`s` y `s[:1]`) ya no se confunden con un ciclo. Cambio de
  comportamiento: quien leía esos valores desde el log de auditoría deja de
  verlos.
- **`workflow`: `Move`, `Claim` y `Release` usan control de concurrencia
  optimista.** Antes leían el caso y lo reescribían con
  `UPDATE ... WHERE id = $1`, así que dos llamadas concurrentes sobre el mismo
  caso podían leer el mismo estado y la última escritura pisaba a la primera
  en silencio (dos personas "tomaban" el mismo caso, o un `Move` deshacía un
  `Claim`). Ahora `workflow_case` tiene una revisión de fila: el nuevo campo
  `Case.Revision` (`int64`, distinto de `Case.Version`, que sigue siendo la
  versión de la definición) se lee en cada carga, `Create` lo deja en 0 y
  `Repository.Update` es un compare-and-swap
  (`... SET ..., revision = revision + 1 WHERE id = $1 AND revision = $n`) que,
  si tiene éxito, avanza también el `Case.Revision` en memoria. Si la revisión
  ya no coincide, `Update` devuelve el nuevo centinela `workflow.ErrConflict`
  (envuelto con contexto) y no escribe nada; si el caso no existe, sigue
  devolviendo `workflow.ErrCaseNotFound`. El motor escribe el caso ANTES de
  agregar eventos, así que un `Move`/`Claim`/`Release` en conflicto no agrega
  ningún evento. Aun así, el llamador debe hacer rollback de su transacción
  ante cualquier error (una guarda pudo haber escrito en ella). **Para
  reintentar:** ante `errors.Is(err, workflow.ErrConflict)`, hacer rollback y
  repetir la operación completa desde una lectura nueva (nueva transacción);
  un reintento acotado con backoff corto basta, y conviene volver a evaluar
  si la operación sigue teniendo sentido (p. ej. el caso ya fue tomado por
  otra persona). Bajo aislamiento `REPEATABLE READ`/`SERIALIZABLE`,
  PostgreSQL aborta al segundo escritor con un error de serialización
  (SQLSTATE `40001`) en vez de `ErrConflict`; también es seguro reintentarlo.
  Quien implemente `workflow.Repository` por su cuenta debe respetar el mismo
  contrato. Nueva migración `workflow/migrations/003_workflow_case_revision.sql`:
  agrega `workflow_case.revision BIGINT NOT NULL DEFAULT 0`. **Todo
  consumidor debe correr esta migración ANTES de desplegar esta versión de
  `vogel`** — igual que la 002, no es opcional:
  `workflow/postgres/repository.go` lee y escribe `revision` de forma
  incondicional, así que contra una base de datos sin la 003 fallan
  `Engine.Open`, `Move`, `Claim`, `Release`, `Available`, `EligibilityFor` e
  `Inbox`. Los casos existentes arrancan en revisión 0. Correrla vía
  `migrate.Up` con `workflow/migrations.FS()`, como la 001 y la 002.
  **Orden de despliegue:** la detección de conflictos solo funciona cuando
  TODOS los procesos que escriben `workflow_case` avanzan `revision`. Un
  binario compilado con una versión anterior de `vogel` actualiza el caso sin
  tocar `revision`, así que durante un despliegue gradual (binarios viejos y
  nuevos a la vez) un escritor nuevo puede leer la revisión n, un escritor
  viejo sobrescribir la fila (que sigue en n) y el nuevo confirmar su propia
  escritura en n: el cambio del viejo se pierde sin ningún `ErrConflict`, y
  los escritores viejos nunca detectan conflictos. Aplicar la 003, luego
  reemplazar TODOS los binarios viejos (o detener sus escrituras) antes de
  confiar en `ErrConflict`; mientras tanto se pueden seguir perdiendo
  actualizaciones concurrentes en silencio, igual que antes de este cambio.
- **Cambio incompatible (breaking): `authz/cerbos` usa TLS por defecto.**
  `cerbos.Config.UseTLS` desaparece y lo reemplaza `Plaintext bool`, una
  exclusión explícita: el valor cero conecta por TLS. Antes `UseTLS` valía
  `false` por defecto y eso significaba `cerbos.WithPlaintext()`, así que los
  principales, sus roles y las decisiones de autorización viajaban en texto
  plano salvo que el consumidor se acordara de activarlo. Migración:
  `UseTLS: true` → quitar el campo; `UseTLS: false` (o no declararlo) →
  `Plaintext: true`, solo si el PDP realmente escucha sin TLS (p. ej. el
  contenedor local de desarrollo). Un consumidor que no declaraba `UseTLS` y
  apunta a un PDP sin TLS deja de conectar hasta agregar `Plaintext: true`.
- **`examples/boilerplate`: `CERBOS_TLS` se reemplaza por `CERBOS_PLAINTEXT`**
  (`false` por defecto). Sin ella la conexión a Cerbos usa TLS; el `.env` de
  desarrollo del README la pone en `true` para el contenedor de
  `docker-compose.developer.yaml`, así que la experiencia local no cambia.
  `CERBOS_TLS` ya no se lee, y si sigue definida (con cualquier valor, incluso
  vacía) el arranque falla con un error que nombra `CERBOS_PLAINTEXT` como
  reemplazo, en lugar de pasar a TLS en silencio y responder 503 en cada
  autorización contra un PDP sin TLS.
- **Las llamadas HTTP salientes de `notification/sendgrid`, `storage/s3` y
  `auth/zitadel` tienen un timeout acotado por defecto.** Antes ninguna lo
  tenía: un proveedor que dejaba de responder colgaba la goroutine para
  siempre si el contexto del llamador no traía deadline.
  - `notification/sendgrid`: cada envío usa un `http.Client` propio con
    `Timeout` de 30s (`Config.HTTPTimeout`). El SDK solo arma la plantilla de
    la request; ya no se envía por `rest.DefaultClient` (un `http.Client` sin
    timeout y global), y como cada `Send` construye su propia request, los
    envíos concurrentes tampoco comparten el cuerpo que el SDK mutaba en el
    cliente. La respuesta se lee hasta 64 KiB. Si la lectura del cuerpo falla
    tras un 2xx, el envío se informa como aceptado y el error se registra en
    nivel Warn (sin datos personales): devolver error haría que un llamador
    que reintenta enviara el correo dos veces.
  - `storage/s3`: `s3.Options.HTTPClient` es un `awshttp.BuildableClient`
    que conserva los valores de transporte del SDK y agrega
    `ResponseHeaderTimeout` de 60s (`Config.ResponseHeaderTimeout`): la espera
    de las cabeceras de respuesta una vez escrita la request (incluido el
    cuerpo de un `Upload`). Si el valor es menor que los del SDK (30s de dial,
    10s de handshake TLS), también acota la conexión. No acota la
    transferencia del cuerpo de la respuesta ni fija `http.Client.Timeout`:
    un `Download` largo y sano sigue transmitiendo mientras el llamador lea,
    y la transferencia completa se acota con el contexto. El presign no hace
    I/O y no cambia.
  - `auth/zitadel`: el discovery OIDC y la descarga de JWKS (al construir y
    al refrescar ante un `kid` desconocido) usaban `http.DefaultClient`
    porque `oauth.DefaultJWTAuthorization` le pasa `nil` a `oauth.WithJWT`;
    ahora `New` llama a `oauth.WithJWT` con un cliente de timeout 10s
    (`Config.HTTPTimeout`).
- **`notification/sendgrid`: el log de envío exitoso ya no incluye
  destinatario ni asunto.** `email sent via SendGrid` registraba `to` (la
  dirección completa, con nombre) y `subject`; ambos son datos personales (un
  asunto suele nombrar a la persona o su caso). Ahora registra solo `status`
  y `message_id` (la cabecera `X-Message-Id` de SendGrid, que permite cruzar
  el envío con su activity feed sin exponer datos). Quien filtraba o contaba
  envíos por `to` o `subject` en sus logs debe usar `message_id`.
- **`notification/smtp`: el log de envío exitoso ya no incluye destinatario
  ni asunto**, por la misma razón que en `notification/sendgrid`. `email
  sent via SMTP` queda sin atributos.
- **`postgres`: `RequireTLS` exige que pgx verifique el certificado del
  servidor.** Antes bastaba con que el DSN habilitara TLS, así que
  `sslmode=require` (y `prefer`, el valor por defecto sin `sslmode`) pasaba el
  chequeo aunque pgx aceptara cualquier certificado: el tráfico iba cifrado
  pero un intermediario podía leerlo. Con `RequireTLS: true`, `NewPool` ahora
  falla al arrancar con `sslmode` `disable`, `allow`, `prefer` (o ausente) y
  `require` sin `sslrootcert`, y acepta `verify-full` (recomendado),
  `verify-ca` y `require` con `sslrootcert` (que libpq y pgx tratan como
  `verify-ca`). El chequeo lee la configuración ya parseada, por lo que cubre
  también DSN clave/valor, `PGSSLMODE` y DSN con varios hosts; el mínimo de
  TLS 1.2 se aplica ahora también a los hosts de respaldo (`Fallbacks`), que
  antes quedaban sin él. **Cambio de comportamiento para quien usa
  `RequireTLS` con `sslmode=require`:** cambiar el DSN a
  `sslmode=verify-full` (con `sslrootcert` si la CA del servidor no está en
  el almacén del sistema, como la de RDS). Con `RequireTLS: false` nada
  cambia. El ejemplo del comentario de `Config.URL` usa `verify-full`.
- **`examples/boilerplate`: el compose de despliegue separa los roles de la
  base y deja de publicarla.** `migrate`, `api` y `worker` se conectaban con
  el superusuario `postgres` y una contraseña fija en el archivo, y Postgres
  se publicaba en el puerto 5433 del host. Ahora `deploy/initdb/10-roles.sh`
  crea `app_migrator` (dueño del esquema; lo usan `migrate` y el nuevo paso
  `grants`) y `app_runtime` (`api` y `worker`: `SELECT` e `INSERT` sobre
  `audit_log`, `SELECT` sobre las tablas de versión, DML sobre las tablas de
  la aplicación y de River, y `MAINTAIN` en River desde PostgreSQL 17 para su
  reindexador), y `grants` aplica `deploy/initdb/runtime-grants.sql` después
  de cada `migrate up`. Las contraseñas salen de `deploy/.env`
  (`POSTGRES_PASSWORD`, `APP_MIGRATOR_PASSWORD` y `APP_RUNTIME_PASSWORD`,
  obligatorias: si falta una, `docker compose` falla antes de arrancar) y
  `api` y `worker` las reciben vacías salvo la propia. Postgres ya no publica
  puertos; el compose de desarrollo sigue publicando el 5433. El runbook
  documenta que en producción los DSN deben usar `sslmode=verify-full` contra
  un PostgreSQL con TLS. Quien ya usaba este compose debe agregar las tres
  variables a `deploy/.env` y actualizar el volumen existente sin borrarlo:
  `10-roles.sh` es idempotente y se puede correr a mano como superusuario,
  y el nuevo `deploy/initdb/upgrade-ownership.sql` transfiere a
  `app_migrator` las tablas, secuencias, funciones, tipos y el esquema de
  River que las migraciones anteriores crearon como `postgres` (sin
  `REASSIGN OWNED`, que PostgreSQL rechaza para el superusuario de arranque
  y que movería también objetos de toda la base). El procedimiento está en la
  sección 0 del runbook, «Actualizar un volumen existente».
- **`examples/boilerplate`: build de contenedores endurecido.** Nuevo
  `.dockerignore` (el `Dockerfile` hace `COPY . .`) que excluye `.env*`,
  claves y certificados, `.git`, `deploy/`, `bin/`, coverage y carpetas de
  herramientas locales, para que ningún secreto quede en una capa de la
  imagen. Las imágenes base (`golang:1.26-alpine3.23`, `alpine:3.23`) y la de
  Postgres del compose de despliegue quedan fijadas por digest, con el tag a
  la vista. Las imágenes de la aplicación ya no usan `:latest`: su tag sale
  de `APP_VERSION` en `deploy/.env` (obligatoria), y `migrate`, `api` y
  `worker` corren con el sistema de archivos raíz de solo lectura y un
  `tmpfs` en `/tmp`. Quien ya usaba este compose debe definir `APP_VERSION`.
- **`examples/boilerplate`: `/v1/healthz` ya no expone el error de la base,
  Swagger solo con opt-in explícito y CORS sin credenciales.** El chequeo
  profundo devolvía a cualquier llamador sin autenticar el texto del error
  del ping (`checks.database.error`), que puede nombrar hosts, puertos, roles
  y detalles de TLS; ahora responde solo `status: down` y el error queda en
  el log del servidor (`NewHealthHandler` recibe un `*slog.Logger`; `/readyz`
  también registra la causa), solo cuando el estado cambia: `Error` al pasar
  de sana a caída y `Info` al recuperarse, para que un llamador anónimo no
  llene el log con un error por cada sondeo durante una caída.
  `/v1/swagger/*` se montaba siempre; ahora solo si
  `RouterConfig.EnableSwagger`, que `main.go` toma de la nueva variable
  `SWAGGER_ENABLED` (por defecto `false`; con `APP_ENV=production` y `true`
  el arranque falla), bajo `SecurityHeaders` y con una CSP propia que
  permite el script y los estilos inline de swagger-ui. No depende de
  `APP_ENV` porque el compose de despliegue corre con `development` (su
  Postgres no sirve TLS) y no debe publicar la descripción de la API; en
  desarrollo local hay que agregar `SWAGGER_ENABLED=true` al `.env`. CORS pasa a
  `AllowCredentials: false`: la autenticación es un Bearer token, no una
  cookie.
- **`examples/api`: `/metrics` sale del router público.** Se sirve en un
  listener interno aparte (`METRICS_ADDR`, por defecto `127.0.0.1:2112`; no
  `9090`, el puerto por defecto del propio Prometheus), así que el puerto de
  la API ya no expone las métricas de Prometheus a cualquier llamador;
  `/healthz` sigue público. Si `METRICS_ADDR` está ocupada o es inválida, el
  arranque falla con un error que la nombra (probado). Un test recorre el router
  con `chi.Walk` y falla si alguna ruta bajo `/api/` se registra sin
  `RequirePermission` o `RequireAccess`.

## [0.8.0] — 2026-09-30

### Agregado

- `httpx/response`: el sobre de error admite un identificador estable por error
  de dominio (`error`, SCREAMING_SNAKE_CASE, p. ej. `CORREO_EN_USO`) y el campo
  ofensor (`field`), ambos `omitempty`. Nuevos `ErrorWith(w, r, status, code,
  message, opts...)`, `ErrorOption`, `WithErrorID` y `WithField`; `Error` conserva
  su firma y su JSON (aditivo, sin cambios incompatibles). `code` sigue siendo la
  categoría genérica; los clientes deben decidir por `error`, nunca por `message`.
- `httpx/response`: constante `CodeUnprocessableEntity` (`UNPROCESSABLE_ENTITY`).
- `httpx/response`: `ValidationErrorResponse` incluye `trace_id` (`omitempty`),
  igual que `ErrorResponse`.

## [0.7.0] — 2026-09-30

### Cambiado

- `audit/migrations/002_audit_log_append_only.sql`: `audit_log` pasa a ser
  append-only. Un trigger `BEFORE UPDATE OR DELETE ... FOR EACH ROW` y otro
  `BEFORE TRUNCATE ... FOR EACH STATEMENT` rechazan la operación con SQLSTATE
  `23001` (`restrict_violation`) y un mensaje que empieza con
  `audit_log is append-only`. Cambio de comportamiento, no de API: `Recorder` y
  el repositorio sólo hacen `INSERT` y `SELECT`. Quien mutaba `audit_log` (por
  ejemplo, un helper de test con `TRUNCATE audit_log`) fallará tras correr esta
  migración. Límites: el dueño de la tabla o un superusuario puede deshabilitar
  los triggers; roles, hash chaining y envío externo quedan fuera de alcance.
  Toda purga debe deshabilitar y rehabilitar los triggers en una misma
  transacción (receta en el encabezado de la migración). Corre con
  `migrate.Up` y `audit/migrations.FS()`, sobre tablas con filas existentes.

## [0.6.0] — 2026-09-22

### Agregado

- `workflow.CommentPolicy` (`""`/`"none"` por defecto, `"optional"`,
  `"required"`, con su propio `Valid()`) declara si un `Transition` acepta,
  exige o prohíbe un comentario en el `MoveInput` que lo toma: es historial
  de proceso, nunca dato de dominio. `Transition.Comment` fija la política
  por transición y `Definition.Validate` rechaza un valor no reconocido.
  `MoveInput.Comment` se recorta con `strings.TrimSpace` antes de validarse
  contra esa política y de guardarse (ya recortado) en el `Event.Comment`
  del `EventMoved` correspondiente; el `EventClosed` automático que `Move`
  agrega al entrar a un nodo terminal nunca repite ese comentario (queda
  vacío a propósito). La verificación corre ANTES de mutar el caso o de
  invocar la guarda de la transición, así que un `Move` rechazado por
  comentario no deja al motor a medio camino. Dos centinelas nuevos:
  `workflow.ErrCommentRequired` (política `required` con comentario vacío
  tras recortarlo) y `workflow.ErrCommentNotAllowed` (política `none`/vacía
  con un comentario no vacío, para que la política declarada no mienta).
  Nueva migración `workflow/migrations/002_workflow_event_comment.sql`:
  agrega `workflow_event.comment TEXT NOT NULL DEFAULT ''`. **Todo
  consumidor debe correr esta migración ANTES de desplegar esta versión de
  `vogel`, use o no `Event.Comment`** — no es opcional para quien no le
  interesa el comentario. `workflow/postgres/repository.go` arma
  `eventColumns` incluyendo `comment` de forma incondicional, así que contra
  una base de datos que sólo corrió `001_create_workflow.sql` CUALQUIER
  `AppendEvent`/`ListEvents` falla, y con ellos `Engine.Move`, `Claim`,
  `Release` e `History` — todos, no sólo los que tocan comentarios. El
  sentido seguro es el inverso: código viejo (que nunca lee ni escribe
  `Event.Comment`) sigue funcionando sin cambios contra el esquema ya
  migrado, porque la columna nueva es `NOT NULL DEFAULT ''`. Correrla vía
  `migrate.Up` con `workflow/migrations.FS()`, igual que ya corren
  `001_create_workflow.sql`.

- `workflow.NodeKind` (`""`/`"task"` por defecto, `"decision"`, con su propio
  `Valid()`) y el nuevo campo `Node.Kind` agregan al motor un nodo de
  decisión al estilo compuerta exclusiva BPMN: un caso ya no tiene que fundir
  la acción humana con su destino cuando ese destino depende de datos de
  dominio (p. ej. "¿algún ítem tiene subsidio SEP?" → coordinador SEP;
  si no, Presupuesto). Un `Transition` cuyo `From` es un nodo de decisión se
  llama ruta; `Engine.Move` evalúa las rutas salientes en el orden en que
  aparecen en `Definition.Transitions`, y toma la primera cuya `Guard`
  evalúa verdadero. `Definition.Validate` exige que un nodo de decisión: no
  sea `Start` ni `Terminal`; no declare `Eligible` ni `Deadline`; tenga al
  menos dos rutas salientes; tenga exactamente una ruta sin `Guard` (la
  ruta por defecto), declarada al final; y que ninguna de sus rutas declare
  `CommentPolicy` (una ruta no es una acción humana, no tiene nada que
  comentar). También rechaza cualquier ciclo formado sólo por nodos de
  decisión, porque un caso así nunca llegaría a descansar en ningún lado.
  Cuando `Engine.Move` aterriza en un nodo de decisión sigue enrutando,
  dentro de la misma llamada y la misma transacción `db`, hasta que el caso
  descansa en un nodo de tarea o terminal — un caso nunca se persiste
  descansando en un nodo de decisión. Cada salto agrega su propio
  `EventMoved` (con `Action` igual a la etiqueta de esa transición o ruta y
  `ActorID` igual al actor original de `MoveInput`), pero sólo el primer
  salto (el humano) lleva el comentario; los saltos automáticos siempre
  quedan con `Event.Comment` vacío. Si el caso termina descansando en un
  nodo terminal, el caso se cierra con un único `EventClosed` — pero su
  `Action` toma la etiqueta del ÚLTIMO salto de la cadena (la ruta automática
  ganadora), nunca el `MoveInput.Action` humano original cuando hubo saltos
  de por medio: describe cómo el caso llegó realmente al nodo terminal, no
  lo que pidió el humano. Centinela nuevo `workflow.ErrNoRoute`: si ninguna ruta
  calza (una `Definition` que de algún modo llegó al motor sin pasar por
  `Validate` y le falta la ruta por defecto), `Move` falla con este error y
  no muta el caso ni su historial — toda la cadena de saltos se planea en
  memoria antes de escribir nada. Un error real de una guarda de ruta se
  propaga tal cual, como hoy. Centinela adicional
  `workflow.ErrTooManyDecisionHops`: cinturón y tirantes contra una
  `Definition` patológica que de algún modo evadió el rechazo de ciclos de
  `Validate` — `Move` corta después de un número fijo de saltos
  (`maxDecisionHops`) en vez de girar para siempre.

- `workflow.Transition.Return` (D4): una transición de retorno, para que una
  etapa burocrática (un visto bueno) pueda devolver un caso a CUALQUIER nodo
  de tarea anterior que el caso haya ocupado de verdad — nunca a uno que
  saltó. `Engine.Available` la ofrece, y `Engine.Move` la acepta, sólo si el
  caso ocupó su `To` alguna vez, determinado a partir del historial de
  eventos propio del caso (el nodo de apertura más el `FromState`/`ToState`
  de cada `EventMoved`), nunca por alcanzabilidad en el grafo de la
  `Definition` — un caso que saltó al coordinador SEP nunca ve ofrecido
  "volver al coordinador SEP". Centinela nuevo `workflow.ErrReturnNotVisited`
  cuando `Move` recibe un retorno cuyo destino el caso nunca ocupó; falla sin
  mutar el caso ni su historial, igual que una guarda rechazada. El chequeo
  corre en un orden fijo, antes de mutar nada: primero la política de
  comentario (heredada de D2), después si el caso ocupó el destino, y recién
  al final la `Guard` de la transición, si tiene una — ambas condiciones
  (visitado Y guarda) deben pasar. Un retorno que pasa las tres corre
  exactamente como cualquier otro `Move`: se recalculan `Deadline` y
  elegibilidad para el nodo de destino y se limpia la asignación, sin
  semántica especial de "deshacer". `Definition.Validate` rechaza una ruta
  saliente de un nodo de decisión marcada como retorno (una ruta enruta
  automáticamente sobre datos de dominio; un retorno es una acción humana),
  rechaza un retorno que apunte a un nodo terminal, y rechaza un retorno que
  apunte a un nodo de decisión (un caso nunca descansa ahí; permitirlo
  reactivaría el enrutamiento automático, y un "retorno" podría terminar
  empujando el caso hacia adelante en vez de hacia atrás). `Engine.Available` y
  `Engine.Move` leen el historial del caso a lo sumo una vez por llamada, y
  sólo cuando alguna transición candidata es efectivamente un retorno — el
  costo extra es cero para cualquier `Definition` que no use D4.

### Cambiado

- **Cambio incompatible (breaking):** `workflow.GuardFunc` gana un segundo
  parámetro, `db pgxtx.DBTX`: `func(ctx context.Context, db pgxtx.DBTX, c
  Case) (bool, error)`. El motor pasa siempre el mismo `db` que recibió en
  `Engine.Available`/`Engine.Move`, nunca uno distinto ni `nil` salvo que el
  propio caller haya pasado `nil`, para que una guarda que lea datos de
  dominio (p. ej. "¿algún ítem tiene subsidio SEP?") vea las escrituras que
  el caller ya hizo antes en su misma transacción. Migración: agregar el
  parámetro `db pgxtx.DBTX` a la firma de cada `GuardFunc` registrada.

## [0.5.0] — 2026-09-22

Cierra las tres últimas brechas que le impedían a go-crucible borrar
`pkg/decimalutil`, su wrapper local de `Int64Query`/`BoolQuery`/`DecimalQuery`
y su validador go-playground montado a mano, cuyos errores hoy se envían
crudos al cliente (`{"validation": "<err.Error() de Go>"}`). Aditivo: ninguna
API de `v0.4.0` cambia.

### Agregado

- `request.Validator`: `Int64Query(r, param) *int64` y
  `BoolQuery(r, param) *bool`, con la misma forma que los demás `*Query`
  existentes (ausente/vacío → `nil` sin error; valor presente pero inválido →
  `nil` más un error de campo). `request.Messages.InvalidBoolean` (nuevo) e
  `InvalidDecimal` (nuevo, usado por `decimalx.Query` — ver abajo) se suman a
  `DefaultMessages`/`WithMessages`, y `Validator.Messages()` expone los
  mensajes efectivos de un `Validator` para que un paquete externo (como
  `decimalx`) registre un error con la misma redacción configurada, sin que
  `request` tenga que conocerlo ni importar su dependencia.
- Paquete nuevo `decimalx`: parser acotado de decimales anti-DoS, portado de
  `pkg/decimalutil` de go-crucible con identificadores y documentación en
  inglés. `Parse(s)` acota la longitud del string ANTES de construir nada,
  luego `decimal.NewFromString`, luego `ValidateBounds`; `ValidateBounds(d)`
  es la única definición de las cotas (exponente en `[MinExp, MaxExp]`
  primero, O(1); longitud del coeficiente vía `NumDigits` después) para un
  decimal que llegó ya construido (p. ej. por `encoding/json`, sin pasar por
  `Parse`). `Bounds`/`NewBounds` permiten cotas propias, pero `NewBounds`
  rechaza toda configuración que desactive la guarda (longitud no positiva o
  por encima de `MaxLengthLimit`, un techo duro de 1000 caracteres; rango
  invertido; o un exponente que cruce `MaxExponentLimit`, un techo duro
  de ±1000). La regla de dinero, con la escala como PARÁMETRO (no fija en 2
  como en crucible): `ValidateAmount(d, scale)` corre `ValidateBounds`
  primero y rechaza — sin redondear nunca en silencio — lo que no sobrevive a
  `d.Round(scale)`; `ParseAmount(s, scale)` es `Parse` + `ValidateAmount`. La
  propia `scale` está acotada a `[-MaxExponentLimit, MaxExponentLimit]`
  (`ErrInvalidScale`) antes de llegar a `Round`, por la misma razón de
  materialización que las cotas de `Bounds`. `decimalx.Query(v, r, param)`
  vive en este paquete (no en `request`, que no debe importar
  `shopspring/decimal`) y NO rechaza negativos, porque un monto como el total
  de una nota de crédito es legítimamente negativo. Semántica deliberadamente
  conservada de crucible: rellenar un literal con ceros más allá del
  exponente configurado se rechaza en la cota, aunque el valor resultante sea
  exacto a la escala pedida (`"100.500"` se acepta, `"100.000000000"` se
  rechaza a pesar de valer lo mismo a escala 2); y la cota de `Parse` mide
  caracteres del STRING (el signo cuenta) mientras que la de `ValidateBounds`
  mide dígitos del COEFICIENTE (el signo no cuenta), así que la puerta de
  string es más estricta, nunca más laxa.
- Subpaquete nuevo `decimalx/decimalxtest`:
  `AssertNoDirectNewFromString(t, root, dirs...)`, un guardián estructural
  (basado en un regex sobre archivos `.go` no-test) que falla si algún
  archivo fuera de `decimalx` llama a `decimal.NewFromString`,
  `RequireFromString` o `NewFromFormattedString` directamente en lugar de
  pasar por `decimalx.Parse` — portado de
  `pkg/decimalutil/guard_test.go` de go-crucible.
- Paquete nuevo `validation`: traduce los errores de
  `go-playground/validator/v10` a la misma forma que ya usa
  `request.Validator`, `request.FieldErrors`. `validation.New(opts...)`
  construye un `*validator.Validate` con
  `validator.WithRequiredStructEnabled()` y un `RegisterTagNameFunc` que
  nombra cada campo según su tag `json` (el nombre antes de la primera coma;
  `json:"-"` o sin tag cae al nombre del campo de Go, igual que
  `encoding/json`). `(*Validator).Struct(v)` retorna `(nil, nil)` si `v` es
  válido; ante `validator.ValidationErrors` retorna una entrada por campo,
  con clave igual a la ruta JSON (`fe.Namespace()` sin el segmento raíz:
  `"address.street"`, `"items[0].monto"`) y valor un mensaje de
  `validation.Messages` (`Required` — usado también para las variantes
  condicionales `required_if`, `required_unless`, `required_with`,
  `required_with_all`, `required_without` y `required_without_all`, en vez de
  caer en `Default` —, `Min`/`Max` — conscientes del `reflect.Kind` del
  campo, porque "al menos 3" significa algo distinto para un string, una
  colección o un número —, `OneOf`, y `Default` como respaldo para cualquier
  otro tag). Un campo embebido (anónimo) se aplana igual que `encoding/json`:
  sin tag `json` propio, no aporta segmento — `Base.id` nunca se filtra, la
  clave es `id` — pero con un tag `json` explícito (`Base json:"base"`) se
  conserva como segmento ordinario (`base.id`); aplica también embebido por
  puntero, dentro de un struct anidado, y dentro de elementos de un `dive`.
  Cualquier otro error —
  `*validator.InvalidValidationError` si `v` no es un struct o es `nil` — se
  retorna tal cual: nunca se envía `err.Error()` al cliente.
  `(*Validator).Write(w, r, v)` valida y escribe la respuesta:
  `response.ValidationError` con las claves por campo si es inválido,
  `response.Error` (500, `CodeInternalError`) sin exponer el texto del error
  de Go si es un error de programación. Hay instancias y funciones de
  paquete (`validation.Struct`, `validation.Write`) con `DefaultMessages`,
  igual que `request`. Vive separado de `request` para que un consumidor que
  no valida structs no arrastre `go-playground/validator/v10`.
- Nuevas dependencias directas: `github.com/shopspring/decimal` v1.4.0 (para
  `decimalx`) y `github.com/go-playground/validator/v10` v10.30.1 (para
  `validation`). Ninguna de las dos la importa `request`
  (`go list -deps ./request` lo verifica).

## [0.4.0] — 2026-09-22

Cierra las brechas que impedían a go-crucible borrar sus forks locales de
`request` y `httpx/response`. Compatible hacia atrás: con opciones por defecto,
las respuestas son byte a byte iguales a `v0.3.0`.

### Agregado

- `httpx/response`: `CodeExportTooLarge = "EXPORT_TOO_LARGE"`, para HTTP 413
  cuando un export pedido supera el tope de filas del servidor (distinto de
  `CodeBodyTooLarge`, que es sobre el cuerpo de la solicitud).
- `request.JSONOptional`: un cuerpo vacío devuelve `nil` sin escribir nada y
  deja el destino sin tocar; cualquier otro error se comporta igual que `JSON`.
- `request.Messages`, `request.DefaultMessages`, `request.WithMessages` y
  `request.Decoder` (vía `request.New`): todos los textos de decodificación y
  del `Validator` son localizables, configurados una vez por aplicación. Los
  campos vacíos conservan el texto en inglés por defecto. Las funciones de
  paquete (`JSON`, `JSONWithLimit`, `JSONOptional`, `NewValidator`) usan una
  instancia por defecto. Un `Decoder` que no pasó por `New` (valor cero o
  puntero nil) usa los mensajes por defecto en vez de entrar en pánico.
- `Validator.AddError`: la forma soportada de registrar errores desde parsers
  propios de la app que envuelven al `Validator`.

### Notas

- `Validator.MaxInt` no tiene mensaje: solo acota el valor y nunca registra un
  error, igual que en el fork de go-crucible.

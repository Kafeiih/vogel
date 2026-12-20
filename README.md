# vogel

<p align="center"><img src=".github/vimk.svg" alt="VimK" width="240"></p>

`vogel` es la base compartida en Go extraída de `go-bluprint`, el ancestro común
de `go-crucible` y `go-licencias`. Contiene los paquetes que una auditoría de los
tres repositorios estableció como comprobadamente compartibles: puertos/adaptadores
puros y utilidades pequeñas sin lógica de negocio, pensados para ser consumidos por
ambos sistemas en lugar de duplicados.

Los puertos (interfaces) viven en paquetes sin dependencias; los adaptadores viven
en subpaquetes, de modo que importar un puerto nunca arrastra transitivamente el
AWS SDK, SendGrid o go-mail.

## Documentación

| Documento | Para qué |
|---|---|
| [`docs/MIGRATION_GUIDE.md`](docs/MIGRATION_GUIDE.md) | Cómo `go-crucible` y `go-licencias` adoptan `vogel`: tabla de correspondencia archivo-local → paquete, orden de migración recomendado, y los cambios de firma que rompen. |
| [`docs/workflow.md`](docs/workflow.md) | Guía del motor de `workflow`: modelo, tokens, plazos, traza, operaciones administrativas, persistencia, migraciones y errores. |
| [`docs/STABILITY.md`](docs/STABILITY.md) | Qué garantiza cada paquete, qué cuenta como cambio que rompe, cómo se depreca y qué falta para la v1.0. |
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Cómo preparar el entorno, correr cada suite, enviar un cambio y publicar una versión. |
| [`docs/adr/`](docs/adr/README.md) | Las decisiones de arquitectura vigentes, con sus motivos y las alternativas descartadas. |
| [`docs/WIRING.md`](docs/WIRING.md) | Cómo se componen los paquetes entre sí: quién escribe en `reqctx`, el orden de los middlewares, transacción y auditoría juntas, y los errores de montaje que el compilador no detecta. |
| [`SECURITY.md`](SECURITY.md) | Cómo reportar una vulnerabilidad en privado, versiones con soporte, plazos de respuesta y alcance. |
| [`docs/THREAT_MODEL.md`](docs/THREAT_MODEL.md) | Límites de confianza, flujos y clasificación de datos, superficie de ataque con lo que cubre `vogel` y lo que queda a cargo de cada servicio, casos de abuso y riesgos residuales. |
| [`docs/security/OWASP_CHECKLIST.md`](docs/security/OWASP_CHECKLIST.md) | Auditoría contra la lista de verificación de OWASP: estado y evidencia de cada ítem, qué queda a cargo del consumidor y brechas pendientes. |
| [`examples/api/`](examples/api/) | Una API ejecutable que monta el módulo completo en un solo proceso. La referencia más confiable sobre cómo encajan las piezas. |

Este README es el inventario: qué contiene cada paquete y por qué. Los
documentos de arriba cubren lo que el inventario no puede — cómo se usa todo
junto.

## Crear un servicio nuevo

`create-vogel-app` genera un repositorio nuevo a partir de
[`examples/boilerplate`](examples/boilerplate/), de la misma versión que el
comando:

```bash
go run github.com/kafeiih/vogel/cmd/create-vogel-app@vX.Y.Z mi-servicio
```

Pregunta el *owner* de GitHub y qué componentes opcionales conservar (worker con
River, notificaciones del worker, el PDP de Cerbos empaquetado, storage S3 y,
apagada por defecto, la base BPMS de `workflow`, `action` y `document`);
auditoría, autorización, la validación de tokens, métricas y el contrato OpenAPI vienen siempre. Reescribe
el módulo (`github.com/<owner>/<nombre>`), quita el `replace` de vogel, renombra
las imágenes a `ghcr.io/<owner>/<nombre>[-worker|-cerbos]` y la base a
`<nombre>_db`, corre `go mod tidy`, hace `git init` con un primer commit y
muestra el `gh repo create` para subirlo; no hace ninguna acción remota. Con
`--yes`, `--owner`, `--with` y `--without` corre sin preguntas; `--help` lista
todo. Desde un checkout local de vogel, `--from <ruta>` usa ese boilerplate en
lugar de descargar el del tag (el proyecto queda con un `replace` a esa ruta,
solo para desarrollo). Requiere `v0.10.0` o posterior.

La validación de tokens usa por defecto el adaptador de Zitadel. Con
`--auth oidc` el proyecto usa `auth/oidc` en su lugar, para cualquier proveedor
OpenID Connect estándar: la configuración pasa a `OIDC_ISSUER`,
`OIDC_AUDIENCE`, `OIDC_ROLES_CLAIM` (opcional) y `OIDC_HTTP_TIMEOUT`
(opcional), y el código, los `env.example` y la documentación generados no
mencionan a Zitadel. Sin el flag (o con `--auth zitadel`) la salida es la
misma de siempre. `--auth oidc` requiere una versión de vogel que traiga
`auth/oidc` (desde `v0.30.0`).

La autorización usa por defecto un PDP de Cerbos. Con `--authz local` el
proyecto usa `authz/local` en su lugar: un `authz.Checker` en el proceso, con
la política (roles → recursos → acciones) en `cmd/api/authz-policy.yaml`,
embebida en el binario y revisada en código. El proyecto no lleva el directorio
`cerbos/`, ni el servicio, la imagen, las variables `CERBOS_*` o los jobs de CI
de Cerbos, y el componente `cerbos` se quita solo: `--authz local --with
cerbos` es un error. Sin el flag (o con `--authz cerbos`) la salida es la de
siempre. `--authz local` requiere una versión de vogel que traiga
`authz/local` (desde `v0.30.0`).

### Dentro de un monorepo

Con `--subdir <ruta>` el servicio se genera como una parte de un repositorio
más grande, por ejemplo junto a un frontend:

```bash
go run github.com/kafeiih/vogel/cmd/create-vogel-app@vX.Y.Z mi-sistema \
  --owner kafeiih --subdir services/api
```

El servicio queda en `mi-sistema/services/api` (o en `--dir`, que debe terminar
en esa ruta). GitHub solo lee `.github` en la raíz del repositorio, así que los
workflows pasan a `mi-sistema/.github/workflows/api-ci.yaml` y `api-release.yaml`,
y corren desde `services/api`. Además:

- **CI:** el CI saltea los jobs pesados en un pull request que no toca `services/api`.
- **Release:** se publica con tags `api-vX.Y.Z`, para no chocar con las versiones de otras partes del repo.
- **Dependabot:** `dependabot.yml` pasa a la raíz, con los directorios del servicio.
- **Scripts de CI:** se quedan en `services/api/.github/workflows`.
- **Git:** no hace `git init`. Git queda a cargo del repositorio que contiene el servicio.

Si en la raíz ya existe alguno de esos archivos, no lo pisa y termina con un error.

Límites conocidos:

- **Un servicio por repositorio.** Los nombres de imagen salen del repositorio
  (`ghcr.io/<owner>/<repo>[-worker|-cerbos]`) y los nombres de los jobs no llevan
  el servicio. Si generás dos servicios en el mismo repo, publicarían a las mismas
  imágenes.
- **Sin `dependabot.yml` previo.** Si el repositorio ya tiene uno, generá el
  servicio antes de crearlo. Si no, sumale a mano las entradas `gomod`, `docker` y
  `docker-compose` con los directorios del servicio.

### Con qué se generó: `vogel.json`

En la raíz del servicio (en `services/api` con `--subdir`) queda un
`vogel.json` con la versión de vogel cuya plantilla se copió y las opciones con
que se generó:

```json
{
  "version": "v0.31.0",
  "name": "mi-servicio",
  "owner": "kafeiih",
  "module": "github.com/kafeiih/mi-servicio",
  "auth": "zitadel",
  "authz": "cerbos",
  "components": ["worker", "notification", "cerbos"]
}
```

`subdir` aparece solo en un monorepo. `components` son los componentes
opcionales que se conservaron. El `require` de vogel en `go.mod` sube con cada
actualización de la librería; `version` sigue diciendo de qué plantilla salió
el código copiado (Dockerfile, handlers, configuración, workflows).

Para traer los cambios de la plantilla de una versión nueva, desde el
servicio y con el árbol de git sin cambios pendientes:

```bash
go run github.com/kafeiih/vogel/cmd/create-vogel-app@vX.Y.Z upgrade
```

`upgrade` lee `vogel.json`, genera en un directorio temporal la plantilla de
`version` y la de vX.Y.Z con las mismas opciones, y combina cada archivo en
tres vías:

- si el servicio no lo tocó, lo reemplaza por el nuevo;
- si los dos lo cambiaron, mezcla los cambios y deja los conflictos marcados
  entre `<<<<<<< actual` y `>>>>>>> vX.Y.Z` (un binario en conflicto queda
  como estaba);
- agrega los archivos nuevos y borra los que la plantilla quitó, salvo que el
  servicio los haya cambiado;
- no toca los archivos que solo existen en el servicio.

Con `--subdir`, también actualiza los workflows y el `dependabot.yml` de la
raíz del repositorio. Los componentes que agrega una versión nueva quedan con
su valor por defecto. Al final actualiza `vogel.json`, lista lo que hizo y
termina con código 1 si quedan conflictos. Nunca hace commit: el resultado se
revisa con `git diff`, y después de resolver los conflictos se corre
`go mod tidy`.

Un servicio generado antes de `vogel.json` (v0.32.0) no tiene de dónde leer
sus opciones: `upgrade` muestra el `vogel.json` a escribir, con la versión que
encuentra en el historial de git (el primer commit, o su `go.mod` en un
monorepo).

Cada servicio generado trae `AGENTS.md` (estructura, comandos y cómo
actualizarse), `CLAUDE.md`, que lo importa, y el skill
`.claude/skills/vogel-upgrade`, que lleva a un agente por todo el
procedimiento: árbol limpio, `upgrade --json`, resolver los conflictos con el
changelog a la vista, `go mod tidy`, build, tests y `git diff`, sin hacer
commit. En un monorepo (`--subdir`) el skill no se escribe: lo pone la
herramienta del monorepo.

Al final muestra también las entradas del CHANGELOG de vogel entre las dos
versiones: por qué cambió la plantilla, que es lo que hace falta para resolver
bien un conflicto.

Para agentes y scripts, `upgrade --json` imprime en stdout un solo objeto JSON
(`"schema": "vogel.upgrade/v1"`) con los archivos de cada tipo, ese changelog,
los pasos siguientes como comandos con su directorio y el código de salida; el
progreso va a stderr. Una negativa o un error también es un objeto, con
`error.code` (`usage`, `no-record`, `failed` o `interrupted`), `error.message`
y, sin `vogel.json`, el registro sugerido en `error.record`.

Un servicio generado con `--from` registra la versión que pide su `go.mod`,
pero su código salió de ese checkout local.

## SBOM de cada versión

Cada tag `v*` publica un release con el SBOM (CycloneDX 1.6, JSON) de los dos
módulos del repositorio, generado por `.github/workflows/release.yaml` con
`cyclonedx-gomod` en versión fija:

| Archivo | Módulo |
|---|---|
| `vogel.cdx.json` | La librería (`github.com/kafeiih/vogel`), lo que importa un servicio consumidor |
| `vogel-boilerplate.cdx.json` | `examples/boilerplate`, módulo aparte con sus propias dependencias |
| `SHA256SUMS` | Hash SHA-256 de los dos archivos anteriores |

Para descargarlos y comprobarlos (reemplazar `v0.35.0` por la versión):

```bash
gh release download v0.35.0 -R Kafeiih/vogel -p '*.cdx.json' -p SHA256SUMS
sha256sum -c SHA256SUMS
```

`SHA256SUMS` sale del mismo release, así que detecta una descarga corrupta,
no un release alterado. Desde `v0.14.0` cada archivo lleva además una
atestación de procedencia firmada por el workflow de release, que sí detecta
un archivo alterado o subido a mano:

```bash
gh attestation verify vogel.cdx.json --repo Kafeiih/vogel
```

Un escáner de SBOM (p. ej. `grype sbom:vogel.cdx.json`
u OWASP Dependency-Track) puede cruzar ese inventario con vulnerabilidades
publicadas después del release.

## Mapa de paquetes

| Paquete | Qué es |
|---|---|
| `stringutil` | Parseo flexible de fechas (`ParseFlexibleDate`) y normalización de cadenas de acentos/espacios en blanco (`Normalize`). |
| `reqctx` | Metadatos con alcance de request transportados a través de `context.Context`, independientes de cualquier router HTTP o framework de logging: un ID de request/correlación (`WithRequestID`/`RequestIDFromContext`), el ID de correlación que envió el cliente, aparte y sin confiar en él (`WithClientRequestID`/`ClientRequestIDFromContext`), y `RequestInfo` — IP del cliente y User-Agent (`WithRequestInfo`/`RequestInfoFromContext`). Sin más dependencia que el paquete `context` de la biblioteca estándar. Es el terreno neutral entre `httpx/middleware` (quien escribe) y `logger`/`audit` (quienes leen), de modo que ninguno de los dos tiene que importar al otro. |
| `logger` | Un wrapper delgado de `*slog.Logger` (`Logger`). Lee el ID de request/correlación desde `reqctx` (vía `Logger.WithContext` o, sin él, en cada llamada `*Context`) — no depende de ningún router HTTP, y no posee su propia clave de contexto para el ID de request (esa propiedad se trasladó a `reqctx` — ver el punto 16 más abajo). Redacta como `"[REDACTED]"` el valor de todo atributo con clave sensible (`DefaultRedactedKeys`, la misma lista y reglas de `audit`; `WithRedactedKeys` agrega claves), a cualquier profundidad de grupo. |
| `storage` | El puerto `Storage`: `Upload`, `Download`, `Delete`, `PresignedGetURL`, `PresignedPutURL`. Las URL de descarga prefirmadas sirven el objeto como `attachment` por defecto; `AsAttachment`, `WithContentDisposition` y `WithResponseContentType` ajustan las cabeceras de respuesta. `WithContentLength` firma el tamaño exacto que acepta una URL de subida, y una expiración mayor que el máximo del adaptador devuelve `ErrPresignExpiryTooLong`. Sin más dependencia que la biblioteca estándar. |
| `storage/s3` | Adaptador compatible con S3 (`S3Storage`) que implementa `storage.Storage` mediante el AWS SDK v2. Funciona con AWS S3, MinIO, DigitalOcean Spaces y otros servicios compatibles con S3. Incluye `StorageRegistry` para mantener múltiples storages con nombre. |
| `notification` | El puerto `Notifier`: `Send(ctx, *Message) error`, más `Message.Validate()`. Sin más dependencia que la biblioteca estándar. |
| `notification/smtp` | Adaptador SMTP (`SMTPNotifier`) vía `go-mail`. Abre una conexión nueva por cada `Send` — ver el comentario de documentación de `SMTPNotifier` para el porqué. |
| `notification/sendgrid` | Adaptador de SendGrid (`SendGridNotifier`) vía la API HTTP de SendGrid. |
| `httpx/response` | Envoltorios estándar de respuesta JSON de éxito/error/lista (`response.JSON`, `response.Error`, `response.ValidationError`, `response.JSONList`, ...). El sobre de error lleva `code` (categoría genérica y estable), `error` opcional (identificador estable del error de dominio, p. ej. `CORREO_EN_USO`, con `response.ErrorWith` y `WithErrorID`), `field` opcional (`WithField`) y `message` (texto humano que puede cambiar): los clientes deben decidir por `error`, nunca por `message`. |
| `httpx/middleware` | Middleware HTTP: `Recovery`, `RateLimitJSON`, `RealIP` + `ParseTrustedProxies` (resuelve la IP del cliente desde `X-Forwarded-For`/`X-Real-IP` solo cuando el par directo es un proxy confiable; sin prefijos configurados nunca cree esas cabeceras), `RequestID` (genera en el servidor un ID de request aleatorio por request y lo devuelve en `X-Request-Id`; a diferencia del `middleware.RequestID` de chi nunca adopta el `X-Request-Id` del cliente, que solo se conserva saneado como ID de correlación del cliente), `RequestContext` (el único escritor que completa el ID de request, la IP del cliente y el User-Agent en `reqctx` para cada request entrante — reemplaza al viejo par `RequestInfoMiddleware` + `LoggerRequestID`), `SecurityHeaders`, `StructuredLogger`, `Metrics` (Prometheus), `Authenticate` (ejecuta un `auth.Authenticator` y guarda el principal resultante en el contexto de la request), `RequirePermission` (ejecuta un `authz.Checker` contra el principal autenticado y el `resourceKind`, sin atributos de instancia) y `RequireAccess` + `WriteAccessError`/`WriteAccessErrorFor` (la misma familia de chequeo, pero contra un `access.Guard`, para cuando la ruta también necesita un chequeo por instancia luego de cargar la entidad — ver el paquete `access` y `docs/WIRING.md` §2). |
| `httpx/openapi` | Pegamento entre un servidor *contract-first* generado por `oapi-codegen` (`chi-server` + `strict-server`) y `request`/`response`, sin depender de `oapi-codegen`: errores que llevan su respuesta de vogel (`Fail`, `Respond`, `Invalid`, `WriteError`), los `ResponseErrorHandler`/`RequestErrorHandler` del servidor estricto, `RequestInContext`/`Request` para que el handler valide con `request.Validator`, `ServeSpec` para servir el YAML tal cual, y `Decode`/`DecodeJSON[T]` para que el cuerpo pase por el chequeo de vogel (400/413/415) antes del decodificador generado. Pensado para rutas registradas a mano en chi, cada una con sus guards. |
| `httpx/openapi/openapitest` | `RoutesMatchSpec` (falla si una ruta del router no está en el spec o al revés, con `Prefix` e `Ignore`, y reporta `Ignore` obsoletos) y `SchemaMatchesType[T]` (las propiedades y los `required` de un schema contra los tags JSON de un tipo Go, structs embebidos incluidos). |
| `auth` | El puerto `Authenticator`: `Authenticate(ctx, token string) (*Principal, error)`. Helpers de contexto (`WithPrincipal`/`FromContext`) y errores centinela tipados (`ErrUnauthenticated`, `ErrForbidden`, `ErrServiceUnavailable`) que distinguen 401/403/503. Recibe un token desnudo en lugar de una request: dónde vive la credencial en el cable de transmisión es una decisión de transporte, así que le corresponde a `httpx/middleware`, y un llamador que no tiene una request a mano — un worker que corre bajo una identidad de servicio, una CLI — igual puede resolver un principal. Solo importa `context` y `errors`. |
| `auth/zitadel` | Adaptador de Zitadel (`Authenticator`) que envuelve el `authorization.Authorizer[*oauth.IntrospectionContext]` de `zitadel-go/v3` — ese tipo genérico nunca aparece fuera de este paquete. Prefiere el claim estándar de OIDC `preferred_username` por sobre el campo legado `Username`. Por defecto verifica el JWT localmente; con `Config.Introspection` consulta el endpoint de introspección de Zitadel para que un token revocado deje de valer antes de su `exp` (ver `docs/WIRING.md` §2). |
| `auth/oidc` | Adaptador de cualquier proveedor OpenID Connect estándar (Google, Auth0, Keycloak, un Zitadel propio...) como `Authenticator`, sin SDK de un proveedor concreto. Descubre el emisor por su discovery document, verifica el JWT localmente con las JWKS en caché (se refrescan ante un `kid` desconocido; solo `RS256`, `ES256` o `PS256`; `iss`, `aud`, `exp`, `nbf` e `iat` con un minuto de tolerancia) y exige `Config.Audience`. Los roles salen del claim que indique `Config.RolesClaim`, con ruta de puntos (`roles`, `realm_access.roles`); vacío, sin roles. Un corte del emisor al refrescar las claves se reporta como `ErrServiceUnavailable`. Las llamadas al emisor están acotadas: timeout, respuestas de hasta 1 MiB, sin seguir redirecciones, y descargas de JWKS separadas al menos `Config.JWKSRefreshMinInterval` (30 s por defecto), de modo que tokens con `kid` desconocido o firma falsa no hacen que el servicio golpee al emisor en cada request. Sin introspección: para revocar antes del `exp`, usar `auth/zitadel` (ver `docs/WIRING.md` §2). |
| `authz` | El puerto `Checker`: `IsAllowed(ctx, Principal, Resource, action) (bool, error)`. Un error no nulo significa que la decisión no pudo tomarse (mapearlo a 503); `false` significa una denegación genuina (mapearlo a 403). Sin más dependencia que la biblioteca estándar. |
| `authz/cerbos` | Adaptador de Cerbos (`Checker`) vía el cliente gRPC de `cerbos-sdk-go`. Conecta por TLS por defecto; `Config.Plaintext` lo desactiva explícitamente (solo para un PDP local de desarrollo). Cada llamada al PDP (`IsAllowed`, `Ping`) se acota con `Config.CallTimeout` (por defecto `DefaultCallTimeout`, 2s). `Close()` es un no-op documentado — `cerbos.GRPCClient` en la v0.3.17 no expone ningún método `Close`, así que no hay nada que liberar. |
| `authz/local` | `Checker` en el proceso, sin servicio externo: la política es un archivo YAML (`version: 1`, roles → tipo de recurso → acciones) validado con rigor al cargar (claves desconocidas, roles vacíos y entradas duplicadas fallan). Niega por defecto; un principal sin roles recibe 403, nunca 503. Inmutable tras cargarse, seguro para uso concurrente. Experimental; ver `docs/WIRING.md`. |
| `otel` | Adaptador de OpenTelemetry. `Setup(ctx, Config)` instala un `TracerProvider` que exporta por OTLP/HTTP con muestreo `ParentBased(TraceIDRatioBased)` (10 % por defecto); sin `Endpoint` no instala nada. `Middleware` crea un span por request con `otelhttp`, nombrado según el patrón de ruta de chi; por defecto no adopta el `traceparent` del cliente (trace nuevo con un link), `WithTrustedPropagation` sí. `TraceIDs` es el `logger.TraceIDsFunc` para `logger.WithTraceIDs`; `SampledTraceIDs`, la variante para exemplars (`middleware.WithExemplars`, `postgres.Config.TraceIDs`). `Transport` encaja en el `WrapTransport` de los clientes salientes (propaga el trace, no el baggage) y `Notifier` envuelve un `notification.Notifier` con un span sin datos personales. No lee variables de entorno. Es el único paquete de la biblioteca que depende del SDK de OpenTelemetry — el CI lo verifica. |
| `otel/otelpgx` | Tracer de pgx para `postgres.Config.Tracer`: un span por consulta, batch, `COPY FROM` y conexión, con el texto SQL y nunca los argumentos. |
| `otel/otelriver` | Middleware de River para `worker.WithMiddleware`: un span al encolar y otro al trabajar, y propaga el `traceparent` en la metadata del job (`vogel_traceparent`), así el job queda en el trace del request que lo encoló. Es, junto a `worker`, el único paquete que depende de River. |
| `access` | El chequeo de autorización por instancia, para usarse desde la capa de aplicación (los casos de uso hexagonales) después de cargar la entidad: `Guard` (`New(checker, opts...)`, `Guard.Principal`, `Guard.Check`), el resolutor opcional `PrincipalAttributes` (`WithPrincipalAttributes`) para atributos del principal resueltos en otro sistema (p. ej. sus asignaciones vigentes), memoizado por request vía `WithRequestScope`, y los centinelas propios `ErrUnauthenticated`/`ErrForbidden`/`ErrUnavailable`. Depende sólo de `auth` y `authz` — nunca de `httpx`, chi ni `net/http` (`go list -deps ./access` lo verifica, igual que el punto 17 para `audit`). Existe separado de `authz` (que se mantiene sin dependencias) y de `httpx/middleware` (que sólo puede chequear antes de cargar la entidad, con lo poco que trae la URL) precisamente para no forzar una segunda lectura de la misma fila que el handler ya va a cargar. |
| `pgxtx` | Infraestructura de transacciones de pgx: `PgxTxManager.WithTx`, `DBFromContext`, `TxFromContext`, `RequireTx` (devuelve `ErrNoTx` en vez de caer al pool), la interfaz `DBTX`. Se llama `pgxtx` (y no `repository`) porque contiene infraestructura de transacciones, no repositorios. Vive en la raíz del módulo, como hermano de `postgres`, porque `WithTx` funciona contra cualquier `*pgxpool.Pool` que el consumidor haya construido por su cuenta. |
| `audit` | El puerto de rastro de auditoría: `Entry`, la interfaz `Auditable` (`AuditRepr`/`AuditSnapshot`), el `Recorder` (`Record`, más `Option`s funcionales: `WithSubject`, `WithChange`, `WithAggregate`, `WithAffectedResources`, `WithError`, ...), y el puerto `Repository` (`Create`/`GetByID`/`List`). La retención es por particiones anuales de `audit_log`, no por `DELETE`: ver `audit/postgres`. Lee al actor desde `auth.FromContext` y los metadatos de la request desde `reqctx` — nunca importa `httpx` ni un router (`go list -deps ./audit` no arrastra `chi` ni `httpx`; ver el punto 17). `Recorder.Record` recibe un `Source` (`SourceHTTP`/`SourceWorker`) como argumento obligatorio, no como una opción con valor por defecto — ver el punto 20. |
| `audit/postgres` | `Repository` respaldado por PostgreSQL (`NewRepository(pool)`), portado desde go-licencias: una única consulta `List` que usa `count(*) OVER()` para la paginación (un solo round trip, no dos) y un `Filters.ResourceID` tipado como `*uuid.UUID` (no como `string`). Además mantiene las particiones anuales de `audit_log`: `EnsurePartitions(ctx, yearsAhead)` las crea por adelantado (idempotente; hay que llamarla periódicamente, porque no existe partición `DEFAULT` y un `INSERT` sin partición falla y revierte la transacción de negocio) y `DetachExpired(ctx, retention)` separa las que quedaron enteramente fuera de la retención y devuelve sus nombres, sin borrar nada (la retención la ejecuta el dueño de la tabla, nunca el rol de ejecución). |
| `audit/migrations` | Las migraciones embebidas `001_create_audit_log.sql` (idéntica byte a byte entre go-bluprint, go-crucible y go-licencias) `002_audit_log_append_only.sql` (deja la tabla append-only; ver «Ejecutar las migraciones…» más abajo) y `003`/`004` (convierten `audit_log` en una tabla particionada por año sin copiar filas; ver «`audit_log` está particionada por año» más abajo) expuestas como un `fs.FS` vía `migrations.FS()`, lista para pasarse a `migrate.Up`. Ver «Ejecutar las migraciones de la librería junto a las de la aplicación» más abajo. |
| `audit/httpx` | La capa de consulta HTTP de `audit`: el DTO `Response` con `ToResponse`/`ToResponseList`, `FiltersFromRequest` (parsea `audit.Filters` desde los query params, `resource_id` incluido, y rechaza con 400 los filtros de texto libre de más de `MaxFilterLength` caracteres), `Messages`/`DefaultMessages`/`WithMessages` para la copia visible al usuario, y un `Handler` con `List` y `GetByID` listo para montar. Las piezas se exportan por separado a propósito: una aplicación que necesita sus propias anotaciones de Swagger escribe su handler reusando el parseo y el mapeo, en lugar de duplicarlos. Vive en un subpaquete y no en `audit` para que `audit` nunca alcance `net/http` — el CI lo verifica. |
| `request` | Helpers de request HTTP: `JSON` / `JSONWithLimit` / `JSONOptional` (decodificación JSON con `Content-Type` obligatorio — `application/json` o `application/*+json`, desactivable por `Decoder` con `AllowAnyContentType()` —, límite de tamaño, rechazo de campos desconocidos y de datos tras el primer valor, con respuestas mapeadas a 400/413/415) y `Validator` (acumula errores de validación por campo para query params y parámetros de URL de chi: `UUIDParam`, `IntQuery`, `Int64Query`, `BoolQuery`, `TimeQuery`, `DateQuery`, `Enum`, `MaxLen` (largo máximo en caracteres), `PublicIDParam`, ...). Cada rechazo de input queda registrado como evento `WARN` sin el payload (`WithLogger` elige el logger). |
| `decimalx` | Parser acotado de decimales (`Parse`, `ValidateBounds`) anti-DoS para strings de dinero provenientes de una request: `shopspring/decimal` guarda un decimal como (coeficiente, exponente) de forma perezosa, así que cualquier operación que lo materialice (comparar, serializar, codificarlo para una columna NUMERIC) puede colgar un worker con una carga de pocos bytes si no se acota antes. La regla de dinero, con la escala como parámetro (`ValidateAmount(d, scale)`, `ParseAmount(s, scale)`): rechaza — nunca redondea en silencio — lo que no sobrevive a `d.Round(scale)`. `Bounds`/`NewBounds`/`MaxExponentLimit` permiten cotas propias sin poder desactivar la guarda. `Query(v, r, param)` vive acá (no en `request`, que no debe importar `shopspring/decimal`) y no rechaza negativos. |
| `decimalx/decimalxtest` | `AssertNoDirectNewFromString(t, root, dirs...)`: guardián estructural para el test suite de una app consumidora, que falla si algún archivo fuera de `decimalx` llama a los constructores de string de `shopspring/decimal` directamente en lugar de pasar por `decimalx.Parse`. |
| `validation` | Traduce los errores de struct de `go-playground/validator/v10` a `request.FieldErrors` (una clave por campo JSON, nunca el texto crudo de Go): `New`/`Struct`/`Write` con un `RegisterTagNameFunc` que nombra cada campo según su tag `json`, y `Messages`/`WithMessages` para localizar la redacción de `required`, `min`/`max` (conscientes del `reflect.Kind` del campo), `oneof` y cualquier otro tag. `Write(w, r, v)` registra el evento de seguridad de `request` y escribe `response.ValidationError` (inválido) o `response.Error` con 500 (error de programación, sin exponer el texto de Go). Vive separado de `request` para que un consumidor que no valida structs no arrastre `go-playground/validator/v10`. |
| `config` | Primitivas para leer y validar variables de entorno: lectores tipados con valores por defecto (`String`, `Bool`, `Int`, `Int32`, `Duration`, `StringSlice`), un lector de variable obligatoria (`Require`), un acumulador `Errors` para que una falla de arranque reporte todos los problemas de una sola vez, y validadores semánticos (`ValidURL`, `IntRange`, `OneOf`, `MinMax`). Deliberadamente **no** define structs de configuración de la aplicación — esos permanecen en la app consumidora. |
| `postgres` | `NewPool(ctx, Config, *slog.Logger) (*pgxpool.Pool, error)`: un constructor de pgxpool con tracing de queries lentas (`SlowQueryTracer`), métricas de pool para Prometheus (`PoolMetricsCollector`), `statement_timeout` / `lock_timeout` / `idle_in_transaction_session_timeout` del lado del servidor (configurables, con valores por defecto razonables), y un error duro de arranque cuando `RequireTLS` está activado pero el DSN no hace que pgx verifique el certificado del servidor (exige `sslmode=verify-full`, `verify-ca`, o `require` con `sslrootcert`). |
| `migrate` | Acceso programático a migraciones de goose v3 propiedad de la *aplicación consumidora* (este paquete no embebe ninguna propia): `Up`, `Down`, `UpTo`, `UpByOne`, `Status`, todas recibiendo un `fs.FS` explícito. Cada corrida adquiere un advisory lock de PostgreSQL a nivel de sesión vía `goose.WithSessionLocker`, de modo que las invocaciones concurrentes de `migrate up` se serializan en lugar de competir por la carrera (race). `Options.TableName` selecciona una tabla de versión de goose distinta de la predeterminada, de modo que un conjunto de migraciones numerado de forma independiente (por ejemplo, `audit/migrations`) puede correr contra la misma base de datos que las propias migraciones de una aplicación sin colisionar — ver «Ejecutar las migraciones de la librería junto a las de la aplicación» más abajo. |
| `worker` | Procesamiento de trabajos en segundo plano sobre River (`github.com/riverqueue/river`) respaldado por PostgreSQL: la interfaz `Queue` (`Enqueue`, `EnqueueTx`, `Start`, `Stop`), la implementación `RiverQueue`, `Migrate` y `EnsureSchema`. A diferencia del resto del módulo, la interfaz y su implementación viven en el MISMO paquete y River se importa abiertamente: un consumidor que define jobs ya importa River de todos modos (`river.WorkerDefaults[T]`, `river.Job[T]`), así que esconderlo detrás de un puerto aparte sería ceremonia sin beneficio. `Config` es propio de `vogel` (`Schema`, `DefaultMaxWorkers`, `Queues`) porque el paquete no lee variables de entorno. Los trabajos periódicos se registran con la opción funcional `WithPeriodicJobs` — ver el punto 21 más abajo. |
| `workflow` | Motor genérico de workflow/BPM: `Definition`, `Case`, `Event`, bloques paralelos con tokens y políticas de join, reglas de asignación, plazos y traza encadenada. **No guarda dato de dominio alguno**: un `Case` lleva sólo una referencia. Depende sólo de `uuid`, `pgxtx` y `reqctx`. Ver la [guía](docs/workflow.md). |
| `workflow/postgres` | `Repository` de `workflow` sobre PostgreSQL. Todas las operaciones reciben un `pgxtx.DBTX`, de modo que el consumidor decide si corren dentro de su transacción. Ver la [guía](docs/workflow.md#persistencia-y-migraciones). |
| `workflow/migrations` | Migraciones embebidas de `workflow` (`migrations.FS()`), con su propia tabla de versión `workflow_db_version`. Varias exigen reemplazar los binarios al desplegar: ver los [cuidados](docs/workflow.md#cuidados-al-desplegar). |
| `workflow/workflowhttp` | `Status(err) (status, code, ok)` traduce los errores centinela de `workflow` a un estado HTTP y a un código de `httpx/response`. Es un paquete aparte para que `workflow` no dependa de HTTP. Ver la [guía](docs/workflow.md#errores-y-workflowhttp). |
| `workflow/calendar` | Plazos en días hábiles para `Node.DeadlineRule`: `BusinessDays(n, loc, holidays)` y `Rules`, que implementa `workflow.DeadlineResolver`. Ver la [guía](docs/workflow.md#días-hábiles-con-workflowcalendar). |
| `document` | Documentos PDF generados desde plantillas: `Template` (nombre, versión, cuerpo HTML ejecutado con `html/template`, que escapa todo dato interpolado), el puerto `Renderer` (HTML → PDF), la interfaz `Signer` (sólo el puerto: la firma electrónica queda fuera de alcance), el puerto `Repository` y `Service` (`Generate`, `Get`, `ListByCase`, `FindByVerificationKey`). `Generate` renderiza, sube el PDF con `storage.Storage` e inserta los metadatos (dominio, external id, caso opcional, plantilla y versión, sha256, tamaño, clave de storage y una clave de verificación aleatoria URL-safe); si el insert falla tras subir, intenta borrar el objeto y devuelve el error original. No depende de `workflow`: referencia el caso sólo por su ID. |
| `document/gotenberg` | `Renderer` contra la ruta Chromium HTML de Gotenberg (`POST {base}/forms/chromium/convert/html`, campo multipart `files` con `index.html`) sobre HTTP plano: `*http.Client` inyectable, timeout, tamaño de respuesta acotado (`ErrResponseTooLarge`) y respuestas no 2xx como `ErrUnexpectedStatus`; un PDF demasiado grande y los 400, 409 y 422 de Gotenberg envuelven además `document.ErrRenderRejected`. Sin más dependencia que la biblioteca estándar y `document`. |
| `document/firmagob` | `document.Signer` contra FirmaGob, la FEA del Estado de Chile (API Firma v2, `POST {base}/firma/v2/files/tickets`), solo PDF y sin SDK. `SignPDF(ctx, pdf, Request)` firma con el RUN (solo dígitos), el propósito y, en firma atendida, el OTP; sin OTP es firma desatendida. `Signer(Request)` ata esos datos y devuelve un `document.Signer`. El token es un JWT HS256 con hora de Santiago (zona embebida), acotado a 30 min; una solicitud de más de 5 MB no se envía. Errores tipados: `ErrRejected`, `ErrOTPInvalid`, `ErrOTPLocked`, `ErrUnavailable`, `ErrUnexpectedStatus`, `ErrInvalidResponse`; el secreto, el JWT y el OTP nunca salen en un error. FirmaGob no guarda el documento firmado ni da código de verificación: quien integra conserva el PDF. Experimental. |
| `document/postgres` | `Repository` respaldado por PostgreSQL para `document`: `Insert`, `GetByID`, `ListByCase`, `GetByVerificationKey`, `GetBySourceKey`, `ExistsForCase`, todas sobre un `pgxtx.DBTX`. |
| `document/migrations` | Migraciones embebidas vía `migrations.FS()`, con su propia tabla de versión (`document_db_version`): `001_create_document.sql` crea la tabla `document_record` (con el prefijo del paquete, como `workflow_case`, para no chocar con una tabla `document` del consumidor; sin foreign key a `workflow_case`, para poder usarla sin el motor; `source_key` único y nulo cuando no hay origen). |
| `action/migrations` | Migraciones embebidas vía `migrations.FS()`, con su propia tabla de versión (`action_db_version`): `001_create_action_attempt.sql` crea `action_attempt`, una fila por intento de un efecto (sin foreign key a `workflow_case`, como `document_record`), única por `(job_id, attempt, snooze)` porque River le devuelve el número de intento a un trabajo en snooze, y de sólo agregado con los mismos triggers y SQLSTATE 23001 que `audit_log` (la receta de purga está en la cabecera). Sólo se usa si el worker lleva `action.WithAttemptLog`. |
| `document/docflow` | Une `document` con el motor y con `action`: `Exists(svc, plantilla)` es un `workflow.GuardFunc` que sólo deja avanzar si el caso ya tiene un documento de esa plantilla (la generación corre en segundo plano, así que un paso que lo necesita lo exige con este guard), y `Generate(svc, db, build)` es el `action.Handler` de un efecto que genera documentos: completa el caso, el dominio y la clave de origen `<caso>/<seq>/<efecto>` (`Run.IdempotencyKey()`) desde la ejecución, de modo que un reintento devuelve el documento ya guardado; una entrada inválida, una plantilla que falla (`ErrTemplate`), un PDF vacío (`ErrEmptyPDF`) o un documento que el `Renderer` rechaza (`ErrRenderRejected`) cancela el trabajo, y cualquier otro error se reintenta. |
| `action` | Ejecuta en segundo plano los efectos que declara una `workflow.Definition`. `Registry` implementa `workflow.EffectSink`: `Register(nombre, Handler)` (rechaza nombre vacío, handler nil o duplicado), `RegisterPrefix(prefijo, Handler)` para una familia de efectos nombrados por clave (`document:acta`; gana el nombre exacto y después el prefijo más largo, y el prefijo solo no es un efecto), `HasEffect` para que `Engine.Register` valide los nombres, y `Dispatch`, que encola un trabajo de River (`Kind` `vogel_action`) por cada (caso, `seq` del evento, efecto), con el `TokenID` del evento en `Args` y `Run` con `worker.Queue.EnqueueTx` en la misma transacción del `Move`, que debe ser el `db` que recibió el motor — un rollback no encola nada, y si `db` no es una `pgx.Tx` falla con `pgxtx.ErrNoTx`; los trabajos son únicos por esa tripleta, así que redespachar el mismo evento no duplica. `Worker` (registrado con `AddWorker`) ejecuta el `Handler`: un error se reintenta, `river.JobCancel(err)` falla en forma permanente y un efecto desconocido se reintenta con backoff (en un despliegue escalonado, un worker de la versión anterior puede tomar un efecto que sólo registra la nueva). `Run` trae `Actor`, el actor estructurado del evento que disparó el efecto; `Run.SystemActor()` es el actor con el que un `Handler` escribe de vuelta en un caso (`ActorSystem`, `vogel_action:<efecto>`, en nombre del actor del evento), y `Run.IdempotencyKey()` (`<caso>/<seq>/<efecto>[/<parte>]`, igual en cada reintento) es la clave que un `Handler` le pasa a quien llama. Con `NewWorker(reg, WithAttemptLog(pool))` cada intento deja una fila en `action_attempt` (ver `action/migrations`) con su resultado (`succeeded`, `retry`, `cancelled`, `snoozed`, `discarded`, `unknown_effect`), la clase del error (tipo Go y centinela, nunca el mensaje), `request_id`, `trace_id` (con `WithTraceIDs`), el actor y lo que el `Handler` pasó a `RecordResult(ctx, Result{Ref, Digest})`; una escritura fallida no falla el trabajo, se registra y suma en `vogel_action_attempt_log_errors_total`. La escritura ocurre después del `Handler` y retiene el slot del worker hasta `WithAttemptLogTimeout` (5 s por defecto); `vogel_action_attempt_log_duration_seconds` mide cuánto tarda cada una. `AttemptRepository` (`ListByCase`, `ListByEvent`; `action/postgres.AttemptRepository` sobre Postgres) los lee para la línea de tiempo del caso. Efecto incluido: `NotifyHandler`, sobre `notification.Notifier`, con destinatarios y mensajes que arma el llamador; con varios mensajes encola un trabajo por mensaje (`Run.Part`), así que un envío fallido no reenvía los que ya salieron. `webhook` está planificado. |
| `idempotency` | Claves de idempotencia para mutaciones (OWASP 17.13): un cliente manda una clave con el pedido y un reintento con la misma clave recibe la respuesta del primero en vez de ejecutar la mutación otra vez. `Request{Scope, Key, Fingerprint}` (la clave vale dentro de su `Scope`, y la misma clave con otra huella es `ErrKeyReused`), `Response{Status, Header, Body}`, `Fingerprint(partes...)` (SHA-256 con largo antepuesto) y `ErrInvalidRequest`/`ErrInProgress`. Dos capas sobre el mismo almacenamiento: `idempotency/postgres.Store.Do` dentro de la transacción de la mutación (exactamente una vez) y el middleware de `idempotency/httpx` para cualquier handler. |
| `idempotency/postgres` | `Store` sobre `idempotency_key`. `Do(ctx, tx, req, fn)` reclama la clave en la transacción del llamador, ejecuta `fn` y guarda su respuesta en esa misma transacción: la clave, la mutación y la respuesta confirman o se deshacen juntas. Un duplicado concurrente espera a la primera transacción y después reproduce la respuesta (commit) o ejecuta (rollback). `Reserve`/`Complete`/`Release` son el camino del middleware: una reserva con plazo (`locked_until`) y un token, de modo que un pedido lento cuya reserva tomó otro no puede guardar ni liberar la del nuevo dueño. `WithTTL` (24 h por defecto) fija cuánto protege una clave; `DeleteExpired(ctx, db, limit)` borra las vencidas por lotes, desde un trabajo periódico del consumidor. |
| `idempotency/httpx` | `Middleware(Config{Store, DB, Lease, Required, MaxRequestBytes, MaxResponseBytes, Logger})` aplica `Idempotency-Key` a las rutas que envuelve, después de la autenticación. La clave se acota al principal, el método y la ruta (`Scope`, un hash con prefijo `http:` que no colisiona con los de `Store.Do`), y la huella cubre método, ruta, query y cuerpo (que lee acotado y restituye al handler). Guarda una respuesta menor a 500 y la reproduce con `Idempotent-Replayed: true`; 409 mientras el primer pedido corre, 422 si la clave se usó con otro pedido, 400 sin encabezado cuando `Required`, 503 si falla el almacenamiento; un 5xx, un pánico o una respuesta más grande que `MaxResponseBytes` liberan la clave. Sólo guarda los encabezados que puso el handler (no los de middlewares externos como `X-Request-ID`, y nunca `Set-Cookie`). Un pedido sin principal pasa sin tocar. Las escrituras del handler y la respuesta guardada no comparten transacción: si el proceso cae entre ambas, un reintento después del plazo (`Lease`, 1 min por defecto) ejecuta de nuevo; para exactamente una vez, `Store.Do`. |
| `idempotency/migrations` | Migraciones embebidas vía `migrations.FS()`, con su propia tabla de versión (`idempotency_db_version`): `001_create_idempotency_key.sql` crea `idempotency_key`, con clave primaria `(scope, key)`, la huella, el estado (`in_progress`/`completed`), la respuesta guardada, el plazo y el token de la reserva, y `expires_at` con su índice para `DeleteExpired`. No es un registro de auditoría: las filas vencen y se borran. |

## Ejecutar las migraciones de la librería junto a las de la aplicación

`audit/migrations` incluye su propia `001_create_audit_log.sql`, numerada de forma
independiente de como estén numeradas las propias migraciones de la aplicación. Si
ambos conjuntos registraran las versiones aplicadas en la tabla predeterminada de
goose, `goose_db_version`, el `001` de la librería y el `001` de la aplicación
colisionarían — el que corriera en segundo lugar se vería como "ya aplicado" y
sería omitido silenciosamente, o fallaría directamente.

Ejecute los dos conjuntos contra la misma base de datos con dos llamadas separadas
a `migrate.Up`, dándole al conjunto de la librería su propia tabla de versión
mediante `migrate.Options.TableName`:

```go
import (
	"github.com/kafeiih/vogel/audit/migrations"
	"github.com/kafeiih/vogel/migrate"
)

// Application migrations track in goose's default "goose_db_version" table.
if err := migrate.Up(ctx, dbURL, appMigrationsFS); err != nil {
	return err
}

// Library migrations track in their own table, independently versioned from
// the application's own 001, 002, ... — migrations.DefaultTableName is
// "vogel_db_version".
if err := migrate.Up(ctx, dbURL, migrations.FS(), migrate.Options{
	TableName: migrations.DefaultTableName,
}); err != nil {
	return err
}
```

Ambas llamadas adquieren el advisory lock de PostgreSQL a nivel de sesión de
`migrate` de forma independiente (ver el punto 10 más abajo), de modo que
ejecutarlas una tras otra en el arranque de la aplicación es seguro incluso con
múltiples réplicas compitiendo por migrar al iniciar. `migrate.Status` y las demás
funciones de `migrate` aceptan las mismas `Options` para consultar el estado del
conjunto de la librería por separado del de la aplicación.

### `audit_log` es append-only

`002_audit_log_append_only.sql` instala triggers que rechazan `UPDATE`, `DELETE` y
`TRUNCATE` sobre `audit_log` con SQLSTATE `23001` (`restrict_violation`) y un mensaje
que empieza con `audit_log is append-only`. La tabla es evidencia (los consumidores
reconstruyen «quién hizo qué y cómo estaba el registro en el instante T» desde sus
filas y snapshots), así que una fila escrita no puede reescribirse.

Límites de la garantía: el dueño de la tabla o un superusuario puede ejecutar
`ALTER TABLE audit_log DISABLE TRIGGER ...` y reescribir la historia; la separación
de roles, el encadenado por hash y el envío a almacenamiento externo quedan fuera de
alcance. La retención ya no pasa por deshabilitar los triggers y borrar: se separa una
partición anual (ver la sección siguiente). Los tests de integración que limpiaban
`audit_log` con `TRUNCATE` o `DELETE` deben pasar a una base nueva por test o a una
transacción con rollback.

### `audit_log` está particionada por año

`003_audit_log_partition_prepare.sql` y `004_audit_log_partition_convert.sql` convierten
`audit_log` en una tabla particionada por rango de `created_at` (una partición por año,
`audit_log_y<AAAA>`) **sin copiar filas**: la tabla existente pasa a llamarse
`audit_log_legacy` y se engancha como la partición más antigua. La clave primaria pasa a
ser `(id, created_at)`. Los triggers append-only siguen valiendo para toda partición,
también las que se creen después.

No existe partición `DEFAULT`, a propósito: una fila para un año sin partición hace
fallar el `INSERT` en vez de acumularse en silencio. Como `audit.Record` corre dentro
de la transacción de negocio, ese fallo revierte la escritura de negocio, así que algo
debe llamar periódicamente a `Repository.EnsurePartitions(ctx, yearsAhead)` (una vez al
día alcanza; el boilerplate lo hace con un job de River). El rol de ejecución solo
necesita `EXECUTE` sobre `vogel_audit_log_ensure_partitions(integer)`.

La retención es `Repository.DetachExpired(ctx, retention)` (o
`SELECT vogel_audit_log_detach_expired(interval '7 years')`), que separa las
particiones cuyo límite superior ya quedó fuera de la retención y devuelve sus
nombres. Nunca borra: el dueño de la tabla archiva las tablas separadas (conservan sus
filas y siguen siendo append-only) y recién entonces las elimina con `DROP TABLE`.
Hay que ejecutarla como dueño (el rol de ejecución no puede), en un momento tranquilo:
toma un lock breve sobre `audit_log` por partición y falla a los 5 segundos en lugar de
encolar escrituras.

### Un rol para migrar, otro para servir

Los triggers solo protegen `audit_log` si el rol con el que la aplicación se
conecta **no** es el dueño de la tabla. Quien corre las migraciones queda como
dueño, así que una aplicación que migra al arrancar con su propio
`DATABASE_URL` puede deshabilitar los triggers y la garantía append-only se
pierde. En producción, separá los roles:

- **Migrador** (`app_migrator`): dueño del esquema y de las tablas. Solo lo usa
  el paso de migración del despliegue, nunca el proceso que atiende requests.
- **Runtime** (`app_runtime`): el rol de la API y del worker. No es dueño de
  nada; sobre `audit_log` tiene solo `SELECT` e `INSERT`.

```sql
-- Como superusuario, una vez por base:
CREATE ROLE app_migrator LOGIN PASSWORD '...';
CREATE ROLE app_runtime  LOGIN PASSWORD '...';
GRANT CREATE, USAGE ON SCHEMA public TO app_migrator;
-- En PostgreSQL < 15, PUBLIC puede crear en el esquema public por defecto:
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO app_runtime;

-- Como app_migrator, después de aplicar las migraciones:
GRANT SELECT, INSERT ON audit_log TO app_runtime;
-- Tablas propias de la aplicación (y las de workflow, si se usa):
GRANT SELECT, INSERT, UPDATE, DELETE ON <tablas> TO app_runtime;
-- Tablas de versión de goose: un proceso que corre migrate.Up al arrancar
-- (como el boilerplate) solo las lee cuando no hay nada pendiente.
GRANT SELECT ON goose_db_version, vogel_db_version TO app_runtime;
```

Las migraciones se aplican con la URL del migrador (en el boilerplate,
`./api migrate up`) antes de arrancar los procesos con la URL del runtime. Si
el runtime arrancara con una migración pendiente, fallaría por falta de
permisos, que es el comportamiento buscado. El lock de `migrate` es un
advisory lock de sesión, que no requiere permisos sobre ninguna tabla. La purga de retención descrita
arriba también la ejecuta el migrador, por ser el dueño.

## Correcciones aplicadas durante la extracción

Los paquetes de origen tenían veinte problemas conocidos; todos se corrigieron
como parte de este port, en lugar de arrastrarse. El punto 21 no es un problema
de origen sino una divergencia entre los dos consumidores que hubo que resolver
al unificarlos, y el punto 24 es una capacidad agregada después del port
inicial, no una corrección:

1. **`logger` ya no importa chi.** El `pkg/logger` original leía el ID de request
   directamente desde `github.com/go-chi/chi/v5/middleware`, acoplando un paquete
   de logging a un router HTTP. `logger` ahora posee su propia clave de contexto
   (`WithRequestID` / `RequestIDFromContext`); `httpx/middleware.LoggerRequestID`
   es el puente que lee el ID de request de chi y lo alimenta a esa clave.
   `Logger.WithContext` fue reescrito para usar esta clave en lugar de ser código
   muerto.
2. **`pgxtx.PgxTxManager.WithTx` es seguro ante panics.** Un panic dentro del
   callback ahora revierte la transacción (mediante un `defer`/`recover`) antes
   de volver a lanzar el panic, en lugar de dejar filtrada una transacción
   abierta hasta que el pool la desaloje. Cubierto por
   `TestPgxTxManager_WithTx_PanicInCallback_RollsBackAndPropagates`.
3. **`notification/smtp` documenta su comportamiento real en lugar de
   contradecirlo.** El ADR original afirmaba un "connection pool"; el código
   abría una conexión SMTP nueva en cada `Send`. Este port mantiene el
   dial-per-send (más simple, siempre correcto, sin preocupaciones de
   concurrencia por cliente compartido) y lo declara explícitamente en el
   comentario de documentación de `SMTPNotifier`, incluyendo una referencia a
   lo que necesitaría una implementación con pool si el volumen de envíos
   llegara a justificarlo.
4. **`httpx/middleware.Metrics` ya no entra en panic ante un doble registro.**
   El original llamaba a `prometheus.MustRegister` en `init()`, lo que entra en
   panic si se construye más de una vez. Ahora es
   `NewMetrics(reg prometheus.Registerer) (*Metrics, error)` (un `reg` nulo usa
   por defecto `prometheus.DefaultRegisterer`), que trata `AlreadyRegisteredError`
   como éxito reutilizando el colector existente. Cubierto por
   `TestNewMetrics_DoubleConstruction_DoesNotPanic`.
5. **El límite de bytes de `request.JSON` estaba mal por 2.** Los tres
   repositorios de origen escribían `maxBytes := 1_048_578 // 1mb`; el valor
   real de 1 MiB es `1_048_576`, y el error tipográfico ya se había copiado a un
   segundo sitio de llamada en uno de los repositorios. Corregido a
   `1_048_576` (`request.JSONWithLimit` también permite que los llamadores
   sobrescriban el límite por endpoint). Cubierto por
   `TestJSON_DefaultLimitIsExactly1MiB`.
6. **`config` ganó validación semántica, no solo chequeos de presencia.** El
   `config.Load()` de origen solo verificaba "¿esta variable de entorno no está
   vacía?" — un error tipográfico en `NOTIFICATION_PROVIDER` (por ejemplo,
   `sendgrdi`) caía silenciosamente al valor por defecto de SMTP y deshabilitaba
   el envío de correo, sin nada más que un log `Warn` para advertirlo. `config`
   agrega `ValidURL`, `IntRange`, `OneOf` y `MinMax`, más un acumulador `Errors`
   para que una falla de arranque reporte todas las variables faltantes/inválidas
   de una sola vez en lugar de una por reinicio.
7. **`postgres.NewPool` falla rápido cuando no se puede honrar `RequireTLS`.**
   El `applyTLSConfig` de origen solo elevaba la versión mínima de TLS *si el
   DSN ya tenía TLS habilitado*; un DSN con `sslmode=disable` producía
   silenciosamente una conexión en texto plano mientras el llamador creía que
   `RequireTLS` había surtido efecto — el código de origen incluso documentaba
   el hueco sin cerrarlo. Ahora, en cambio, devuelve un error de arranque que
   nombra la configuración culpable. Cubierto por
   `TestApplyTLSConfig_RequireTLSTrueWithDisabledDSN_FailsFast` y una prueba de
   integración que demuestra que el camino positivo sigue preservando
   `ServerName` (ver `postgres_test.go`).
8. **`postgres` agrega los tres timeouts del lado del servidor que ninguno de
   los tres repositorios configuraba**: `statement_timeout`, `lock_timeout` e
   `idle_in_transaction_session_timeout`, aplicados mediante el hook
   `AfterConnect` de `pgxpool` con valores por defecto configurables y
   razonables. `idle_in_transaction_session_timeout` es el más importante: es
   el único backstop del lado del servidor contra un handler que se cuelga
   mientras mantiene abierta una transacción y sus locks — `statement_timeout`
   no ayuda ahí porque no hay ningún statement en ejecución. Verificado contra
   un contenedor real en `TestNewPool_AppliesServerSideTimeouts`.
9. **`postgres.PoolMetricsCollector` ya no entra en panic ante un doble
   registro** — la misma clase de bug y la misma forma de corrección que
   `httpx/middleware.Metrics` (punto 4): `NewPoolMetricsCollector(pool, reg)`
   ahora devuelve `(*PoolMetricsCollector, error)` y reutiliza un colector ya
   registrado en lugar de llamar a `MustRegister`. Cubierto por
   `TestNewPoolMetricsCollector_DoubleConstruction_DoesNotPanic`.
10. **`migrate` ahora usa locks.** Ninguno de los runners de migración de los
    tres repositorios tomaba ningún lock, así que dos invocaciones concurrentes
    de `migrate up` (dos jobs de CI, dos init containers, una corrida manual
    solapada con un pipeline) podían intercalar DDL contra la misma base de
    datos. `migrate` ahora construye su `goose.Provider` con
    `goose.WithSessionLocker` (un advisory lock de PostgreSQL a nivel de
    sesión), serializando las corridas concurrentes en lugar de dejarlas
    competir. Verificado contra un contenedor real con 5 llamadas concurrentes
    a `migrate.Up` en `TestUp_ConcurrentInvocations_SerializeInsteadOfRacing`.
    Una migración que necesite `CREATE INDEX CONCURRENTLY` igual debe usar la
    anotación de goose `-- +goose NO TRANSACTION`, dado que PostgreSQL rechaza
    ese statement dentro de una transacción — ver el comentario de
    documentación en `migrate/runner.go`.
11. **`auth`/`authz` eliminan por completo la multi-tenencia basada en
    org_id — nunca funcionó.** Ambos sistemas de origen reflejaban un
    `UserContext.OrgID` en cada recurso de Cerbos para que los roles derivados
    pudieran comparar `principal.attr.org_id == resource.attr.org_id`, pero
    `ResourceForUser` copiaba ese org_id directamente del mismo principal, así
    que la comparación siempre era `X == X` — siempre verdadera. Incluso con
    ese bug corregido, la instancia de Zitadel del propietario tiene
    exactamente una organización ("intranet"), con la separación por sistema
    hecha en cambio a nivel de proyecto/aplicación, de modo que
    `urn:zitadel:iam:user:resourceowner:id` devuelve el mismo valor para cada
    usuario en cada sistema: nunca hubo un segundo valor contra el cual
    comparar. `org_id` tampoco aparece en ninguna consulta de repositorio ni en
    ninguna migración de ninguno de los dos sistemas. `Principal.OrgID`,
    `extractOrgID`, y el reflejo de org_id en `ResourceForUser`/`principalAttr`
    desaparecieron, junto con la rama de "tratar como no autenticado si falta
    org_id" que fallaba ruidosamente y que existía solo para proteger ese
    mecanismo muerto. La separación real entre sistemas es la validación de
    audience de OIDC, que el SDK de Zitadel ya realiza.
12. **`auth/zitadel` prefiere `preferred_username` por sobre el campo legado
    `Username`.** go-crucible leía `authCtx.Username` directamente, que queda
    vacío para tokens provenientes de un flujo conforme al estándar;
    go-licencias ya llevaba esta corrección. Portada aquí para que el único
    adaptador de este módulo lo haga bien.
13. **Una caída del PDP/IdP ahora se mapea a HTTP 503, nunca a 401/403/500.**
    go-crucible devolvía 500 cuando el chequeo de Cerbos fallaba; go-licencias
    devolvía deliberadamente 403 (su DEC-08, "para evitar un oráculo"); la base
    colapsaba también el `ServiceUnavailableErr` de Zitadel en 403. Los tres
    dejan al monitoreo ciego a la diferencia entre "el cliente hizo algo mal" y
    "nuestra infraestructura está caída", y ninguno de 401/403/500 es
    reintentable de forma significativa como sí lo es 503. Tanto
    `httpx/middleware.Authenticate` (proveedor de identidad) como
    `httpx/middleware.RequirePermission` (punto de decisión de política) ahora
    mapean un error del lado del proveedor a 503, una denegación genuina a
    403, y credenciales faltantes/inválidas a 401 — ver los comentarios de
    documentación de ambos para el razonamiento completo. Esto reemplaza
    deliberadamente el DEC-08 de go-licencias.
14. **Los mensajes de auth/authz orientados al usuario ya no están fijados en
    español dentro del código.** Los orígenes devolvían literales como
    `"No tenés permisos para realizar esta acción"` incrustados en una
    librería — algo que un paquete compartido no debería poseer en un único
    idioma. `httpx/middleware.AuthMessages` (con `DefaultAuthMessages` para
    valores por defecto neutrales en inglés y `WithAuthMessages` para
    sobrescribirlos) hace configurable el texto de 401/403/503; cada sistema
    consumidor establece su propio texto localizado.
15. **`ZitadelAuthWithRole`, `IsGrantedRole` y `PrincipalFromUser` no fueron
    portados.** Los tres estaban exportados en cada repositorio de origen sin
    ningún sitio de llamada fuera de los tests. El comportamiento de
    `wildcardResourceID = "*"` de `RequirePermission` *sí* se mantuvo — es
    estructural, no cosmético: Cerbos rechaza cualquier recurso con un ID
    vacío antes de evaluar una política, lo cual de otro modo se manifiesta
    como un 500 en cada ruta a nivel de colección (list/create).

16. **`audit_log.request_id` finalmente se asigna.** En los tres repositorios
    de origen, `request_id` estaba declarado en el DTO, mapeado desde la
    entidad y persistido por el repositorio — y nunca se asignaba en ningún
    lado. Cada fila de auditoría en producción tiene `request_id = NULL`, lo
    cual hace imposible vincular una entrada de auditoría con las líneas de
    log de su request, determinar que varias filas escritas por una operación
    fueron una sola acción, o seguir un cambio hasta el background job que
    generó. `audit.Recorder.Record` ahora lee el ID de request desde `reqctx`
    en el mismo paso incondicional en el que lee al principal actuante — no
    detrás de una opción que se pueda omitir por separado — de modo que un
    futuro sitio de llamada no pueda completar el actor mientras "olvida" el
    ID de request, como siempre hizo hasta ahora cada sitio de llamada.
    Cubierto por `TestRecord_RequestIDInContext_IsPersistedOnEntry` y
    `TestRecord_NoRequestIDInContext_LeavesRequestIDNilWithoutError` en
    `audit/recorder_test.go`, y verificado de punta a punta contra una base de
    datos real en `audit/postgres/repository_integration_test.go`.
17. **`audit` ya no importa la capa de transporte HTTP.** El
    `application/audit/recorder.go` de origen llamaba a
    `middleware.UserFromContext`/`middleware.RequestInfoFromContext` — un
    puerto de la capa de aplicación importando `interfaces/http/middleware`,
    la dirección equivocada, y la razón por la que este paquete no pudo
    publicarse en la tanda 3. `audit.Recorder` ahora lee al actor vía
    `vogel/auth.FromContext` y los metadatos de la request vía `vogel/reqctx`,
    ambos paquetes con pocas dependencias orientados a la aplicación.
    `go list -deps ./audit` no arrastra `chi`, ni `httpx`, ni `net/http`.

    El último de esos puntos requirió un segundo paso. `Authenticator`
    originalmente recibía un `*http.Request`, y como Go resuelve dependencias
    por paquete y no por archivo, todo consumidor que importaba `auth` solo
    para leer un `Principal` heredaba `net/http` — `audit` entre ellos.
    Angostar el puerto a un token desnudo la eliminó desde la fuente.
18. **Los metadatos con alcance de request tienen un único dueño: `reqctx`.**
    `logger` solía poseer su propia clave de contexto para el ID de request;
    `httpx/middleware.RequestInfoMiddleware` poseía por separado una clave no
    exportada para IP/User-Agent, con una vía de escape exportada
    `RequestInfoContextKey()` solo para que los tests pudieran inyectar
    valores. Ambos son ahora `reqctx.WithRequestID`/`RequestIDFromContext` y
    `reqctx.WithRequestInfo`/`RequestInfoFromContext`.
    `logger.Logger.WithContext` lee el ID de request desde `reqctx` en lugar
    de una clave que posee él mismo, de modo que el ID que llega a una línea
    de log y el que llega a una fila de `audit_log` son demostrablemente el
    mismo valor. `httpx/middleware.RequestContext` reemplaza al viejo par
    `LoggerRequestID` + `RequestInfoMiddleware` con un único middleware que
    escribe los tres valores en `reqctx`; el propio `middleware.RequestID` de
    chi sigue siendo la fuente del ID upstream. El `RequestInfoContextKey()`
    exportado desapareció — los tests usan `reqctx.WithRequestInfo`
    directamente.
19. **Las migraciones propiedad de la librería obtienen su propia tabla de
    versión de goose.** `audit/migrations` comienza su propia numeración en
    `001`, exactamente igual que las propias migraciones de cada aplicación
    consumidora, de modo que una tabla `goose_db_version` compartida vería a
    los dos `001` como la misma versión. `migrate.Options` ganó `TableName`
    (una opción provista por el llamador, no una constante fijada dentro de
    `migrate`, dado que ese paquete no posee migraciones propias y no tiene
    opinión sobre el esquema de nombres de ningún consumidor en particular),
    de modo que las migraciones de la librería se registran en su propia
    tabla. El nombre lo elige cada conjunto, no la librería: `audit` usa
    `vogel_db_version` (`audit/migrations.DefaultTableName`) por ser el
    primero que existió, `workflow` usa `workflow_db_version`, `action`, `action_db_version` e `idempotency`, `idempotency_db_version`. Cada
    conjunto de migraciones de `vogel` numera desde `001`, así que dos
    conjuntos que compartan tabla colisionan igual que la librería y la
    aplicación: un tercer conjunto necesita su propio nombre, no reusar el de
    `audit`. Verificado contra una base de datos
    real, con ambos conjuntos reutilizando la versión `1` y aplicándose ambos
    por completo, en `TestUp_IndependentTableNames_DoNotCollide`
    (`migrate/runner_integration_test.go`).
20. **Las entradas de auditoría de un background job declaran su origen
    explícitamente.** El `Recorder.Record` de cada repositorio de origen
    fijaba `Source` en `"http"` por defecto dentro del struct literal, así que
    un worker o job programado que lo llamara — ninguno lo hizo jamás,
    precisamente porque no había ningún valor correcto al cual recurrir por
    defecto — habría producido una fila con forma de HTTP para un trabajo que
    nunca tocó una request. `Recorder.Record` ahora recibe `Source`
    (`SourceHTTP` o `SourceWorker`) como argumento posicional obligatorio, no
    como una `Option`, de modo que cada sitio de llamada declara su origen en
    lugar de heredar uno. Una entrada `SourceWorker` legítimamente no tiene ID
    de request a menos que su contexto haya sido a su vez derivado de la
    request que generó el job — ver `TestRecord_SourceHTTP_And_SourceWorker` y
    `TestRecord_WorkerOrigin_RequestIDStillPropagatedWhenPresent`.
21. **Los trabajos periódicos del worker pasaron de parámetro posicional a
    opción funcional.** Los dos consumidores tenían la misma cola sobre River,
    con una única diferencia de firma: go-crucible había extendido
    `NewRiverQueue(pool, workers, periodicJobs []*river.PeriodicJob, cfg,
    logger)` para su sweep nocturno, mientras go-licencias seguía con
    `NewRiverQueue(pool, workers, cfg, logger)`. Portar cualquiera de las dos
    tal cual rompía al otro consumidor. La firma unificada deja los parámetros
    obligatorios como estaban y mueve los trabajos periódicos a
    `WithPeriodicJobs`, de modo que go-licencias no cambia ninguna llamada y
    go-crucible sólo agrega la opción. `TestBuildRiverConfig_WorkerMode_NoPeriodicJobsOption_MatchesLicenciasShape`
    fija esa equivalencia: si algún día omitir la opción dejara de significar
    «sin trabajos periódicos», el test falla. Los trabajos periódicos siguen
    registrándose únicamente en modo binario worker — un cliente de sólo
    inserción no procesa nada, así que pasarlos junto a un `*river.Workers`
    nulo no los registra.
22. **La capa de consulta de `audit` dejó de duplicarse a mano, y eso cerró
    un agujero.** El DTO, su mapeo y el parseo de filtros eran el mismo código
    en los dos consumidores — mismos campos, mismos json tags, misma
    paginación — salvo en un punto: go-licencias filtra por `resource_id`
    (`*uuid.UUID`) y go-crucible directamente no tiene ese campo en su
    `Filters`. No es una diferencia de diseño: es lo que pasa cuando dos copias
    del mismo código evolucionan por separado. `audit/httpx` lo unifica con el
    filtro incluido. `Queries` no se portó: era `repo.GetByID` seguido de
    `toResponse`, y `vogel` ya expone `Repository`. Los mensajes visibles al
    usuario, que en el origen estaban incrustados en español dentro de la
    librería, salieron a `Messages`/`WithMessages` por la misma razón que el
    punto 14. Y las listas de valores aceptados para `operation_category` y
    `status` se derivan de `audit.Actions()`/`audit.Statuses()` en vez de
    repetirse como literales, con un test que falla si se agrega una `Action`
    sin decidir si además es filtrable.
23. **`StructuredLogger` leía el request ID de chi, no de `reqctx`.** El punto
    18 movió la propiedad de los metadatos de request a `reqctx` y el doc
    comment de `RequestContext` promete que una línea de log y una fila de
    `audit_log` de la misma request quedan enlazadas de forma demostrable,
    porque ambas leen la misma clave. La línea de acceso de
    `httpx/middleware.StructuredLogger` quedó afuera de ese movimiento: seguía
    llamando a `chimw.GetReqID`. Coincidía con lo que veían `logger` y `audit`
    sólo porque hoy los tres valores derivan del mismo ID upstream de chi —
    un request ID que llegara al contexto por otra vía (un worker que lo
    deriva de la request que lo generó, un test que lo inyecta) terminaba en
    la fila de auditoría mientras el log de acceso imprimía vacío. Ahora las
    tres lecturas van a `reqctx`, y el enlace es una propiedad del diseño en
    vez de una coincidencia. El paquete no tenía ni un test; los dos que
    ahora existen (`TestStructuredLogger_ReadsRequestIDFromReqctx`,
    `TestStructuredLogger_NoRequestID_LogsEmpty`) son la razón por la que esto
    apareció.

24. **`access` y `RequireAccess` son una capacidad nueva, no una corrección
    heredada de los repositorios de origen — igual que el punto 21.** Ninguno
    de los tres tenía un chequeo por instancia: `RequirePermission` (y su
    equivalente en cada sistema de origen) sólo podía comparar el principal
    contra el `resourceKind` y, a lo sumo, un ID sacado de la URL, porque
    corre antes de que el handler cargue nada. Un chequeo que dependa de un
    dato de la entidad misma — su dueño, su estado, si ya fue enviada — no
    era posible ahí, y la alternativa de que el propio middleware cargara la
    entidad habría significado leer la misma fila dos veces en cada ruta
    protegida (una para el chequeo, otra para el trabajo real del handler).
    `access.Guard.Check`, llamado desde el handler después de su propia
    carga, resuelve eso sin que `authz` deje de ser dependency-free ni que
    `httpx/middleware` tenga que adivinar qué cargar. `RequirePermission`
    ahora es un envoltorio delgado sobre `access.New` + `RequireAccess`, así
    que el mapeo de estados vive una sola vez. `AuthOption` — el tipo función
    que ya usaban `Authenticate` y `RequirePermission` — se dejó exactamente
    igual a propósito: convertirlo en un struct de configuración habría roto
    cualquier `AuthOption` escrito a mano como función literal en código
    consumidor ya existente, a cambio de nada que `RequireAccess` necesitara.

`WithAffectedResources` es la forma prevista de auditar una operación
masiva/por lotes (bulk/batch): una única entrada sobre el recurso primario que
nombra cada fila que tocó, en lugar de iterar y llamar a `Record` una vez por
cada fila afectada dentro de la misma transacción (como hace hoy
`derecho_cobrar/commands.go` de go-licencias) — esto último multiplica los
INSERTs y extiende el tiempo de retención de los locks en proporción al
tamaño del lote sin ningún beneficio, dado que `AffectedResources` es en sí
misma una columna JSON consultable. Ver el comentario de documentación de
`WithAffectedResources` y `TestWithAffectedResources_SetsListOnSingleEntry`.

## Todavía no está acá

Esta es una cuarta tanda. Excluidos deliberadamente, decisiones pendientes:

- **El prefijo de URL `/v1` / `router.go`** — bloqueado por decisiones de
  convergencia entre los dos sistemas sobre convenciones de ruteo.
- **`cmd/`, migraciones (los archivos SQL en sí, más allá de las propias de
  `audit`), Dockerfile, docker-compose, swagger** — fuera del alcance de una
  tanda de librería compartida; son asuntos propios de cada aplicación, no
  puertos/adaptadores compartibles. `migrate/create.go` (un scaffolder de
  archivos de migración) se dejó afuera de igual manera, por ser un asunto de
  CLI/plantilla y no de API de librería. Los jobs concretos de cada dominio
  (`application/jobs/*`) tampoco se portan: el andamiaje es compartible, el
  negocio que corre adentro no.
- **Las anotaciones de Swagger y el registro de rutas de `audit`** — lo único
  que quedó afuera de `audit/httpx` (ver el punto 22). Las anotaciones de
  swaggo se leen de los comentarios sobre las funciones handler de cada
  aplicación, así que una app que quiera documentar estos endpoints escribe su
  propio handler con las piezas exportadas en lugar de montar el `Handler` de
  `vogel`; las rutas y su prefijo siguen siendo decisión de cada app.
- **`null_helpers.go`** (`nullInt`/`nullInt64`) — dejado atrás
  deliberadamente. Devuelve `nil` cuando `n == 0`, confundiendo "sin
  establecer" con un cero legítimo. Además no se usaba en ninguno de los tres
  repositorios de origen.

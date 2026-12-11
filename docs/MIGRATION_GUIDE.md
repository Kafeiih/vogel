# Guía de migración a vogel

Esta guía documenta cómo migrar `go-crucible` y `go-licencias` de su código
duplicado local a `github.com/kafeiih/vogel` (hoy en `v0.28.0`). Es un manual de
ejecución: cada sección indica qué archivo local se borra, qué import lo
reemplaza, y el diff exacto de las llamadas cuya firma cambió.

No cubre pasos aspiracionales. Cada afirmación sobre código local fue
verificada leyendo los archivos de `go-crucible` y `go-licencias` en el
momento de escribir esta guía (2026-09-07); si el código de la app cambió
después, revalidá las rutas antes de aplicar un paso.

## Antes de empezar

### 1. Configurar acceso al repo privado

`vogel` vive en un repositorio privado. Configurá `GOPRIVATE` antes de
cualquier `go get`:

```bash
go env -w GOPRIVATE=github.com/kafeiih/*
```

Esto evita que `go mod download` intente resolver el módulo contra el proxy
público de Go y el checksum database público (`sum.golang.org`), que no
tienen visibilidad de un repo privado.

### 2. Agregar la dependencia

Desde la raíz de `go-crucible` o `go-licencias`:

```bash
go get github.com/kafeiih/vogel@v0.28.0
```

Esto agrega la entrada a `go.mod` y `go.sum`. `vogel` no publica todos sus
paquetes en un único import — cada paquete de la tabla de correspondencia de
abajo se importa por separado (p. ej. `github.com/kafeiih/vogel/audit`,
`github.com/kafeiih/vogel/audit/httpx`), como corresponde a un módulo Go
multi-paquete.

### 3. Versión de Go

`vogel` declara `go 1.25.7` en su `go.mod`. Ambos consumidores son
compatibles sin cambios:

| App | `go` en `go.mod` | Compatible |
|---|---|---|
| `go-licencias` | `1.25.7` | Sí — versión idéntica |
| `go-crucible` | `1.26` | Sí — Go es retrocompatible con módulos importados que declaran una versión de lenguaje igual o menor a la del consumidor |

No hace falta tocar la directiva `go` de ninguna de las dos apps para
adoptar `vogel`.

## Tabla de correspondencia

Dos columnas: qué archivo local se borra (o dónde vive hoy la lógica
duplicada) a la izquierda, qué paquete de `vogel` lo reemplaza a la derecha.
Se cubren los 28 paquetes de `vogel`. Los marcados **"sin equivalente
local"** son capacidad nueva, no reemplazan nada existente.

| Paquete de `vogel` | Archivo local en `go-crucible` | Archivo local en `go-licencias` |
|---|---|---|
| `stringutil` | `pkg/stringutil/normalize.go` (nombre de paquete ya coincide) — `ParseFlexibleDate` **no tiene equivalente genérico**, solo `internal/infrastructure/mp/date_parser.go:ParseMPDate` (5 layouts distintos, específico de MP) | `pkg/stringutil/normalize.go` + `pkg/stringutil/dates.go:ParseFlexibleDate` (equivalente casi 1:1). También existe `pkg/stringutil/monto.go:ParseMonto` (parsing de montos CLP) sin equivalente en vogel — queda local |
| `reqctx` | `internal/interfaces/http/middleware/request_info.go` (vive en `middleware`, no en paquete propio) | `internal/interfaces/http/middleware/request_info.go` (idéntica ubicación) |
| `logger` | `pkg/logger/logger.go` | `pkg/logger/logger.go` |
| `storage` + `storage/s3` | `internal/domain/storage/storage.go` + `internal/infrastructure/storage/s3.go` (además `internal/infrastructure/storage/registry.go` — `StorageRegistry` local, vogel lo cubre con `storage/s3.StorageRegistry`) | `internal/domain/storage/storage.go` + `internal/infrastructure/storage/s3.go` (+ `registry.go`) |
| `notification` + `notification/smtp` + `notification/sendgrid` | `internal/domain/notification/notification.go` + `internal/infrastructure/notification/{smtp,sendgrid}.go` | `internal/domain/notification/notification.go` + `internal/infrastructure/notification/{smtp,sendgrid}.go` |
| `httpx/response` | `internal/interfaces/http/response/{success.go,error.go}` (tiene funciones extra: `JSONWithMessage`, `JSONFail`, `JSONListWithMeta` — quedan locales, vogel no las expone). Desde `v0.4.0`, `CodeExportTooLarge` (`EXPORT_TOO_LARGE`) está upstream; el streaming CSV (`response/csv.go`) queda local | `internal/interfaces/http/response/{success.go,error.go}` (mismas funciones extra locales) |
| `httpx/middleware` | `internal/interfaces/http/middleware/{recovery,ratelimit,security,logger,metrics,auth,authz}.go` | `internal/interfaces/http/middleware/{recovery,ratelimit,security,logger,metrics,auth,authz}.go` |
| `auth` | **sin puerto local separado** — ver nota abajo | **sin puerto local separado** — ver nota abajo |
| `auth/zitadel` | Lógica de adaptador embebida dentro de `internal/interfaces/http/middleware/auth.go` (no hay archivo de infraestructura separado) | `internal/infrastructure/auth/zitadel.go` (`NewZitadelAuthorizer`) |
| `authz` | `internal/domain/authz/authz.go` | `internal/domain/authz/authz.go` |
| `authz/cerbos` | `internal/infrastructure/authz/cerbos.go` | `internal/infrastructure/authz/cerbos.go` |
| `access` | **sin equivalente local** — el chequeo por instancia se hacía a mano en cada handler que lo necesitaba, sin puerto propio | **sin equivalente local** — mismo patrón |
| `pgxtx` | `internal/infrastructure/repository/tx.go` (además expone `AuditDB(ctx)`/`DB(ctx)`, wrappers específicos que quedan locales) | `internal/infrastructure/repository/tx.go` |
| `audit` | `internal/domain/audit/audit.go` + `internal/application/audit/recorder.go` | `internal/domain/audit/audit.go` + `internal/application/audit/recorder.go` |
| `audit/postgres` | `internal/infrastructure/repository/audit_postgres.go` | `internal/infrastructure/repository/audit_postgres.go` (origen del port — ver README de vogel) |
| `audit/migrations` | `internal/infrastructure/database/migrations/001_create_audit_log.sql` | `internal/infrastructure/database/migrations/001_create_audit_log.sql` |
| `audit/httpx` | `internal/application/audit/{dto.go,queries.go}` + `internal/interfaces/http/handler/audit_handler.go` | `internal/application/audit/{dto.go,queries.go}` + `internal/interfaces/http/handler/audit_handler.go` |
| `request` | `internal/interfaces/http/request/{json.go,validate.go}` — desde `v0.4.0`, `JSONOptional` y los mensajes localizables (`request.New(request.WithMessages(...))`) están upstream. Desde `v0.5.0`, `Int64Query` y `BoolQuery` también están upstream (`request.Validator`); solo queda local `DecimalQuery`, que se reemplaza por `decimalx.Query` (ver fila siguiente) | `internal/interfaces/http/request/{json.go,validate.go}` |
| `decimalx` (nuevo en `v0.5.0`) | `pkg/decimalutil/decimalutil.go` (parser acotado de decimales) + el método `DecimalQuery` de `internal/interfaces/http/request/validate.go` | **sin equivalente local** |
| `validation` (nuevo en `v0.5.0`) | El `Validate *validator.Validate` de paquete en `internal/interfaces/http/request/json.go` + `validationFieldErrors` en `internal/interfaces/http/handler/dimension_handler.go:52` (envía `err.Error()` crudo al cliente) | **sin equivalente local** |
| `config` | **sin equivalente 1:1** — `internal/infrastructure/config/config.go` usa helpers privados (`getEnv`, `requireEnv`, `parseInt32`, ...), no funciones exportadas reusables como `vogel/config` | **sin equivalente 1:1** — mismo patrón, helpers privados en `internal/infrastructure/config/config.go` |
| `postgres` | `internal/infrastructure/database/postgres.go` (`NewPostgresPool`) + `internal/infrastructure/database/{slow_query_tracer.go,metrics.go}` | `internal/infrastructure/database/postgres.go` (`NewPostgresPool`) + `internal/infrastructure/database/{slow_query_tracer.go,metrics.go}` |
| `migrate` | `internal/infrastructure/database/migrate/{runner.go,logger.go}` | `internal/infrastructure/database/migrate/{runner.go,logger.go}` |
| `worker` | `internal/domain/worker/worker.go` + `internal/infrastructure/worker/{river.go,schema.go}` | `internal/domain/worker/worker.go` + `internal/infrastructure/worker/{river.go,schema.go}` |
| `workflow` | **sin equivalente local** — motor nuevo | **sin equivalente local** — motor nuevo |
| `workflow/postgres` | **sin equivalente local** — motor nuevo | **sin equivalente local** — motor nuevo |
| `workflow/migrations` | **sin equivalente local** — motor nuevo | **sin equivalente local** — motor nuevo |

**Nota sobre `auth`:** ninguno de los dos consumidores tiene hoy un puerto
`Authenticator` de dominio separado del transporte HTTP. Ambos acoplan el SDK
de Zitadel directamente en `internal/interfaces/http/middleware/auth.go`
(`ZitadelAuth`/`zitadelAuthJSON` en go-crucible, lógica equivalente en
go-licencias). Adoptar `vogel/auth` no es borrar un archivo duplicado: es
introducir una capa de abstracción que hoy no existe. Ver la sección
«`auth` + `auth/zitadel`» más abajo para el patrón concreto.

## Orden de migración recomendado

De menor a mayor riesgo. El criterio: primero lo que no tiene estado ni
cambia de firma (un `go build` alcanza para validarlo), después lo que
cambia de firma pero sigue sin tocar una base de datos en producción
(afecta compilación y textos, no datos persistidos), y al final lo que toca
esquema/migraciones/tablas de versión (un error ahí es más caro de revertir).

1. **Sin estado, sin cambio de firma** — `stringutil`, `config`,
   `httpx/response`, `request`, `decimalx`, `validation`. Reemplazo mecánico
   de import; el compilador marca cualquier desajuste. `decimalx` y
   `validation` cambian el nombre de las funciones (`ParseMonto` →
   `ParseAmount(s, 2)`, `request.Validate.Struct` → `validation.Write`), pero
   no dependen de estado ni de una base de datos — el compilador y los tests
   existentes de cada handler bastan para validar la migración.
2. **Relocación de paquete, sin cambio de firma** — `reqctx`, `logger`,
   `pgxtx`. Cambia de dónde se importa la función, no cómo se llama.
3. **Adaptadores externos con constructor estable** — `storage` +
   `storage/s3`, `notification` + `notification/smtp` + `notification/sendgrid`.
   Firma de los puertos idéntica; solo cambia el import.
4. **Middleware sin cambio de firma** — `httpx/middleware.Recovery`,
   `RateLimitJSON`, `SecurityHeaders`, `StructuredLogger`. Reemplazo directo.
5. **Middleware con cambio de firma (constructor ahora falla)** —
   `httpx/middleware.Metrics`→`NewMetrics` (ahora retorna `error`),
   `postgres.NewPoolMetricsCollector` (ídem). Rompe compilación hasta manejar
   el error; no hay riesgo de datos.
6. **Auth/authz — requiere reestructurar, no solo reemplazar** — `auth` +
   `auth/zitadel`, `authz` + `authz/cerbos`, `httpx/middleware.Authenticate` /
   `RequirePermission` / `AuthMessages`. Cambia comportamiento observable
   (mapeo de errores a status HTTP, mensajes). Sin tocar la base de datos,
   pero sí el contrato HTTP hacia el cliente — probar contra un IdP/PDP de
   staging antes de producción.
7. **`audit` — el cambio de firma más grande, sin tocar todavía el esquema** —
   `audit` (`Recorder.Record` con `Source` obligatorio, `Queries`
   desaparece), `audit/httpx` (`Messages`/`WithMessages`). Rompe todos los
   call sites de `Record`; se corrige con el compilador, pero conviene
   revisar cada sitio a mano porque el argumento nuevo (`Source`) no tiene
   valor por defecto que el compilador pueda inferir.
8. **Tocan base de datos — máximo riesgo, requieren coordinación de
   despliegue** — `postgres` (`NewPool`), `migrate`, `audit/postgres`,
   `audit/migrations`, `worker`. Un error acá corrompe estado persistido o
   dispara colisiones de tabla de versión de goose. Migrar en un entorno de
   staging con una base de datos real antes de producción; ver
   «Verificación posterior».
9. **`workflow` (opcional, no bloquea nada anterior)** — se adopta cuando la
   app decida usar el motor, no como parte de esta migración.

## Cambios de firma que rompen

Esta es la sección más importante del documento. Cada uno de estos cambios
hace que el código actual **no compile** hasta corregirlo, o cambia
comportamiento observable en producción. Revisá esta lista completa antes de
tocar código.

### 1. `worker.NewRiverQueue` — opción funcional en vez de parámetro posicional

- **go-licencias no cambia ninguna llamada.** Su firma actual ya coincide:

  ```go
  // Antes y después, sin cambios:
  queue, err := infraWorker.NewRiverQueue(pool, workers, cfg.Worker, appLogger.Logger)
  ```

  Solo cambia el import: `infraWorker` (`internal/infrastructure/worker`) →
  `github.com/kafeiih/vogel/worker`. El tipo del tercer argumento pasa de
  `config.WorkerConfig` (local) a `worker.Config` (de vogel, mismos 3
  campos) — ver conversión en la sección «`worker`» más abajo.

- **go-crucible reemplaza el parámetro posicional `periodicJobs` por
  `worker.WithPeriodicJobs(...)`.**

  Antes (`cmd/worker/main.go:106-131`):

  ```go
  mpPeriodicJob := river.NewPeriodicJob(
      river.PeriodicInterval(1*time.Hour),
      func() (river.JobArgs, *river.InsertOpts) {
          return jobs.MPSyncJobArgs{}, nil
      },
      &river.PeriodicJobOpts{RunOnStart: false},
  )

  periodicJobs := []*river.PeriodicJob{mpPeriodicJob}
  queue, err := infraWorker.NewRiverQueue(pool, workers, periodicJobs, cfg.Worker, appLogger.Logger)
  ```

  Después:

  ```go
  mpPeriodicJob := river.NewPeriodicJob(
      river.PeriodicInterval(1*time.Hour),
      func() (river.JobArgs, *river.InsertOpts) {
          return jobs.MPSyncJobArgs{}, nil
      },
      &river.PeriodicJobOpts{RunOnStart: false},
  )

  queue, err := worker.NewRiverQueue(
      pool, workers,
      worker.Config{
          Schema:            cfg.Worker.Schema,
          DefaultMaxWorkers: cfg.Worker.DefaultMaxWorkers,
          Queues:            cfg.Worker.Queues,
      },
      appLogger.Logger,
      worker.WithPeriodicJobs([]*river.PeriodicJob{mpPeriodicJob}),
  )
  ```

### 2. `Queries` desaparece — el handler usa `audit.Repository` directamente

Ambos consumidores tienen hoy `internal/application/audit/queries.go` con
`type Queries struct{ repo domainAudit.Repository }`, `NewQueries(repo)`,
`GetByID`, `List`. `vogel/audit/httpx.Handler` no recibe un `Queries`: recibe
`audit.Repository` directamente, porque `Queries` no era más que
`repo.GetByID` seguido de `toResponse` — ver la sección «`audit/httpx`» más
abajo para el diff completo del wiring del handler. Borrar
`internal/application/audit/queries.go` (y `dto.go`, cuyo `ToResponse` pasa a
`audit/httpx.ToResponse`) en ambas apps.

### 3. Mensajes de `auth`/`authz` salen a `AuthMessages` / `WithAuthMessages`

`httpx/middleware.Authenticate` y `RequirePermission` ya no llevan texto en
español incrustado: reciben `opts ...AuthOption`, y cada app pasa
`middleware.WithAuthMessages(middleware.AuthMessages{...})` para fijar sus
tres textos (`Unauthorized`, `Forbidden`, `ServiceUnavailable`). Los textos
españoles actuales — **idénticos en ambas apps** — son:

| Campo `AuthMessages` | Texto actual en ambas apps | Dónde vive hoy |
|---|---|---|
| `Unauthorized` | `"Token inválido o expirado"` (falla de auth) / `"Autenticación requerida"` (sin principal en `RequirePermission`) | `middleware/auth.go` y `middleware/authz.go` respectivamente — **vogel unifica ambos casos en un solo texto** `Unauthorized`, hay que elegir uno |
| `Forbidden` | `"No tenés permisos para realizar esta acción"` (denegación genuina en `RequirePermission`) | `middleware/authz.go` |
| `ServiceUnavailable` | **no existe hoy** — ninguna de las dos apps devolvía 503 antes de esta migración (ver punto 13 del README de vogel: go-crucible devolvía 500, go-licencias 403 por DEC-08) | texto nuevo, a definir por cada app |

Ejemplo de wiring en cada app (idéntico en ambas, dado que el texto actual
coincide):

```go
authMessages := middleware.WithAuthMessages(middleware.AuthMessages{
    Unauthorized:       "Autenticación requerida",
    Forbidden:           "No tenés permisos para realizar esta acción",
    ServiceUnavailable: "Servicio no disponible temporalmente",
})

router.Use(middleware.Authenticate(authenticator, logger, authMessages))
router.With(middleware.RequirePermission(checker, "invoices:invoice", "read", logger, authMessages))
```

**Divergencia de comportamiento a tener en cuenta:** hoy `middleware/auth.go`
devuelve 403 con `"No tenés permisos para acceder a este recurso"` para
*cualquier* error de introspección que no sea "no autenticado" — en vogel,
`httpx/middleware.Authenticate` solo devuelve 403 cuando el `Authenticator`
señala explícitamente `auth.ErrForbidden` (algo que `auth/zitadel` casi nunca
hace, según su propio comentario de documentación); todo lo demás colapsa a
401. Un 403 de auth hoy puede convertirse en 401 después de migrar. Revisar
si algún cliente depende de esa distinción.

### 4. Mensajes de `audit/httpx` salen a `Messages` / `WithMessages`

Mismo patrón, para el handler de auditoría. Los tres textos actuales —
**también idénticos en ambas apps**:

| Campo `Messages` | Texto actual en ambas apps |
|---|---|
| `ListFailed` | `"No se pudo listar las entradas de auditoría"` |
| `NotFound` | `"Entrada de auditoría no encontrada"` |
| `GetFailed` | `"No se pudo obtener la entrada de auditoría"` |

```go
handler, err := httpx.NewHandler(repo, logger, httpx.WithMessages(httpx.Messages{
    ListFailed: "No se pudo listar las entradas de auditoría",
    NotFound:   "Entrada de auditoría no encontrada",
    GetFailed:  "No se pudo obtener la entrada de auditoría",
}))
```

### 5. `Authenticator` recibe un token, no un `*http.Request`

Ninguna de las dos apps tiene hoy un puerto `Authenticator` separado (ver la
nota en la tabla de correspondencia), así que no hay una firma previa a
comparar 1:1 — pero al introducir `vogel/auth`, la extracción del bearer
token pasa a ser responsabilidad exclusiva de `httpx/middleware.Authenticate`
(vía `extractBearerToken`, RFC 6750 §2.1), y el adaptador
`auth/zitadel.Authenticator.Authenticate(ctx, token string)` solo ve el token
desnudo — nunca el `*http.Request`. Cualquier lógica de extracción de header
propia de `middleware/auth.go` (parseo de `Authorization`, chequeo de
scheme `Bearer`) queda reemplazada por el propio middleware de vogel; no hay
que portarla.

### 6. `NewMetrics` / `NewPoolMetricsCollector` ahora devuelven `error`

- **go-crucible**: `middleware.Metrics` hoy es una función middleware directa
  (`func Metrics(next http.Handler) http.Handler`), sin constructor, con
  `prometheus.MustRegister` a nivel de paquete (`init()` o variables
  package-level). `NewMetrics` de vogel es un **constructor** que devuelve
  `(*Metrics, error)`:

  ```go
  // Antes:
  router.Use(middleware.Metrics)

  // Después:
  m, err := middleware.NewMetrics(prometheus.DefaultRegisterer)
  if err != nil {
      return fmt.Errorf("creating metrics middleware: %w", err)
  }
  router.Use(m.Middleware)
  ```

- **`postgres.NewPoolMetricsCollector`**: hoy es `NewPoolMetricsCollector(pool) *PoolMetricsCollector`
  (sin `reg`, sin error, `prometheus.MustRegister` interno). En vogel:

  ```go
  // Antes:
  collector := database.NewPoolMetricsCollector(pool)
  prometheus.MustRegister(collector)

  // Después:
  collector, err := postgres.NewPoolMetricsCollector(pool, prometheus.DefaultRegisterer)
  if err != nil {
      return fmt.Errorf("creating pool metrics collector: %w", err)
  }
  // ya queda registrado adentro de NewPoolMetricsCollector — no llamar MustRegister de nuevo
  ```

### 7. `Recorder.Record` exige `Source` como argumento posicional

Firma actual en ambas apps (`internal/application/audit/recorder.go`):

```go
func (r *Recorder) Record(ctx context.Context, db DBTX, action Action, resourceType, resourceID string, opts ...Option) error
```

Firma nueva (`vogel/audit`):

```go
func (r *Recorder) Record(ctx context.Context, db pgxtx.DBTX, source Source, action Action, resourceType, resourceID string, opts ...Option) error
```

`Source` no tiene valor por defecto — cada call site debe declarar
explícitamente `audit.SourceHTTP` o `audit.SourceWorker`:

```go
// Antes:
recorder.Record(ctx, db, audit.ActionCreate, "invoice", inv.ID.String(),
    audit.WithSubject(inv),
)

// Después — call site dentro de un handler HTTP:
recorder.Record(ctx, db, audit.SourceHTTP, audit.ActionCreate, "invoice", inv.ID.String(),
    audit.WithSubject(inv),
)

// Después — call site dentro de un job/worker:
recorder.Record(ctx, db, audit.SourceWorker, audit.ActionCreate, "invoice", inv.ID.String(),
    audit.WithSubject(inv),
)
```

Ninguna de las dos apps tiene hoy constantes tipadas `SourceHTTP`/
`SourceWorker` — `Entry.Source` es `string` plano con default `"http"` (o
`audit.WithSource("http")` como opción). El compilador marca cada call site
que falte actualizar porque el nuevo parámetro es posicional y obligatorio,
no una `Option`.

### 8. `audit.Filters.ResourceID` es `*uuid.UUID`

- **go-licencias no cambia nada**: su `Filters` local ya tiene
  `ResourceID *uuid.UUID`, idéntico al de vogel.
- **go-crucible gana el campo**: su `Filters` local hoy NO tiene
  `ResourceID`. Es una mejora gratuita — el filtro por recurso llega solo por
  adoptar `vogel/audit`. Si go-crucible documenta `/audit` con Swagger propio
  (ver sección «`audit/httpx`»), agregar la anotación:

  ```go
  //	@Param			resource_id			query		string	false	"Filtrar por ID de recurso (formato UUID)"	Format(uuid)
  ```

  (Texto tomado literal de la anotación ya existente en
  `go-licencias/internal/interfaces/http/handler/audit_handler.go:39`, para
  mantener consistencia entre ambas apps.)

### 9. `migrate.Up` y sus hermanas exigen un `fs.FS` explícito

Los tres repos de origen (`go-bluprint`, `go-crucible`, `go-licencias`)
comparten el mismo `runner.go`, en el que `Up`, `Down`, `UpTo`, `UpByOne` y
`Status` leían un `embed.FS` a nivel de paquete, con una variante `UpFS`
aparte para el caso en que hubiera que pasar otro. `vogel/migrate` no embebe
migración alguna — no posee ninguna — así que el `fs.FS` es un argumento
posicional obligatorio en todas, y `UpFS` desaparece:

```go
// Antes
err := migrate.Up(ctx, dbURL)
err := migrate.UpFS(ctx, dbURL, otroFS)
err := migrate.Status(ctx, dbURL, os.Stdout)

// Ahora
err := migrate.Up(ctx, dbURL, appMigrationsFS)
err := migrate.Up(ctx, dbURL, otroFS)
err := migrate.Status(ctx, dbURL, appMigrationsFS, os.Stdout)
```

Es un cambio que el compilador marca en cada llamada, así que no se puede
pasar por alto: la lista de errores es la lista de sitios a corregir.

**Caso borde**: si el directorio de migraciones propias de la aplicación
contenía ÚNICAMENTE la migración de `audit_log` (la que `audit/migrations`
reemplaza), borrarla lo deja vacío y el `//go:embed *.sql` deja de compilar
por no encontrar archivos. No afecta a `go-crucible` (25 migraciones propias)
ni a `go-licencias` (12), pero sí afectó a `go-bluprint`, que tenía una sola.
La salida es dejar una migración propia real, no un archivo vacío.

### 10. `audit_log` pasa a estar particionada por año (bases con datos)

Aplica a toda base que ya tenga `audit_log` con filas (go-crucible y go-licencias en
producción). Las migraciones `003` y `004` de `audit/migrations` convierten la tabla; no
hace falta escribir ninguna migración propia.

**Qué pasa.** `003` construye en segundo plano un índice único `(id, created_at)` y un
`CHECK (created_at < <corte>)` validado; ninguno bloquea los `INSERT` de forma sostenida (los `ALTER TABLE` breves esperan su lock hasta 5 s y las escrituras nuevas pueden pausarse ese tiempo). `004` renombra la tabla
a `audit_log_legacy`, crea `audit_log` como tabla particionada por rango de `created_at`
(clave primaria `(id, created_at)`), engancha `audit_log_legacy` como la partición más
antigua (hasta el corte: el próximo 1 de enero UTC, o el siguiente si faltan menos de 7
días), crea las particiones anuales hasta 3 años adelante y copia los privilegios de la
tabla anterior al padre. Las filas no se copian ni se mueven, y los triggers
append-only siguen activos en todo momento.

**Cuánto tarda.** `004` solo toca el catálogo: el lock `ACCESS EXCLUSIVE` sobre
`audit_log` dura segundos aunque la tabla tenga millones de filas, y tiene un
`lock_timeout` de 5 s (si no lo consigue, falla sin cambiar nada: reintentar `migrate up`).
`003` es el paso largo: el índice se construye con `CONCURRENTLY` y el `CHECK` obliga a
leer la tabla una vez, así que lleva más cuanto más grande sea, pero sin bloquear las
escrituras. Correr `003` y `004` en el mismo despliegue (`goose up` las aplica seguidas); `003` es `NO
TRANSACTION`, y si se interrumpe se puede volver a correr. El `CHECK` de `003` rechaza las
filas posteriores a su corte (el próximo 1 de enero, o el siguiente si faltan menos de 7
días): si `004` corre después de esa fecha, todo `INSERT` en `audit_log` falla. Si un
despliegue quedó detenido tras `003` durante días, correr `003` de nuevo (`down` y `up`)
antes de `004`.

Mientras `004` espera su lock `ACCESS EXCLUSIVE`, los `INSERT` de auditoría nuevos se
encolan detrás: las escrituras pueden pausarse hasta 5 s (no hay bloqueo prolongado; en
una prueba con 200 mil filas y carga, `004` tardó 96 ms y no falló ningún `INSERT`).
Antes de migrar, eliminar o ajustar toda clave foránea que referencie `audit_log(id)`:
`004` falla (revirtiéndose por completo) al reemplazar la clave primaria anterior.

**Qué cambia para la aplicación.** La clave primaria pasa de `(id)` a `(id, created_at)`:
una clave foránea hacia `audit_log(id)` deja de ser posible. `GetByID` sigue siendo
`WHERE id = $1`, con una búsqueda por índice en cada partición. Hay que dar `EXECUTE`
sobre `vogel_audit_log_ensure_partitions(integer)` al rol de ejecución, que no es
dueño de nada (`examples/boilerplate/deploy/initdb/runtime-grants.sql` lo hace) y
programar `EnsurePartitions` (ver abajo). `vogel_audit_log_detach_expired` no se concede
al rol de ejecución.

**Provisión de particiones.** No hay partición `DEFAULT`: un `INSERT` para un año sin
partición falla, y como `audit.Record` corre en la transacción de negocio, la revierte.
Llamar a `auditpg.Repository.EnsurePartitions(ctx, 2)` una vez al día y al arrancar. En
el boilerplate lo hace un job periódico del worker (`audit_ensure_partitions`) y, además,
la API al arrancar; una aplicación sin worker necesita al menos la segunda. Crear la
partición del año nuevo toma un `ACCESS EXCLUSIVE` sobre `audit_log` y falla a los 5 s
(`55P03`) en lugar de esperar; el job devuelve ese error (River lo reintenta) y se
repite a diario con 2 años de margen, que es lo que absorbe un fallo así.

**Retención.** Programar, como dueño de la tabla (nunca con el rol de ejecución), por
ejemplo una vez al mes en un momento tranquilo:

```go
detached, err := auditRepo.DetachExpired(ctx, 2557*24*time.Hour) // ~7 años; tablas separadas
```

`time.Duration` no tiene años de calendario: `7*365*24*time.Hour` son 2 días menos que
`interval '7 years'` (por eso `2557*24*time.Hour`, 7 años con bisiestos, o `interval '7
years'` directo en SQL). Cualquier valor se aplica sobre el límite superior de cada
partición, así que lo que se separa nunca es más reciente que la retención.

Cada nombre devuelto (`audit_log_y2019`, o `audit_log_legacy` cuando su corte ya
venció) es una tabla independiente que conserva sus filas y sigue siendo append-only. Exportarla
a almacenamiento externo (`pg_dump -t audit_log_y2019` o `COPY`), verificar el archivo
y recién entonces eliminarla con `DROP TABLE` como dueño. `DetachExpired` nunca borra.

**Marcha atrás.** `migrate down` de `004` y `003` restaura una tabla simple con todas las filas, pero
copia las de las particiones anuales a la tabla anterior (lento en tablas grandes) y
falla si `audit_log_legacy` ya se separó por retención. Las
particiones separadas antes no se restauran. Verificar en staging con una copia de la base. Requiere PostgreSQL 13 o superior
(verificado en 13).

## Secciones por paquete

Cada sección: qué se borra, el import nuevo, y el diff de llamada cuando la
firma cambió. Los paquetes cuya migración es un simple cambio de import
(sin diff de llamada) se agrupan.

### `stringutil`

- **go-licencias**: borrar `pkg/stringutil/normalize.go` y
  `pkg/stringutil/dates.go`. `pkg/stringutil/monto.go` (`ParseMonto`) no
  tiene equivalente en vogel — queda local.
- **go-crucible**: borrar `pkg/stringutil/normalize.go`. **No hay
  `ParseFlexibleDate` equivalente que migrar**: `internal/infrastructure/mp/date_parser.go:ParseMPDate`
  prueba 5 layouts distintos (incluye `RFC3339`) que no coinciden con los 3
  de `vogel/stringutil.ParseFlexibleDate` (`DD/MM/YYYY`, `DD-MM-YYYY`,
  `YYYY-MM-DD`) — evaluar aparte si conviene reescribir `ParseMPDate` sobre
  la función de vogel o dejarlo como está.

```go
import "github.com/kafeiih/vogel/stringutil"

normalized := stringutil.Normalize(name)
t, err := stringutil.ParseFlexibleDate(dateStr) // solo go-licencias
```

Sin cambio de firma.

### `config`

No hay reemplazo de archivo 1:1: ambas apps arman `Load() (*Config, error)`
con helpers privados (`getEnv`, `requireEnv`, `parseInt32`, `parseDuration`,
`parseSlice`, `parseBoolDefault`). Migrar significa reescribir esos helpers
privados para usar las funciones exportadas de `vogel/config`:

```go
import "github.com/kafeiih/vogel/config"

// Antes (helper privado):
func getEnv(key, def string) string { ... }

// Después:
port := config.String("PORT", "8080")
debug := config.Bool("DEBUG", false)
maxConns, err := config.Int32("DB_MAX_CONNS", 10)
timeout, err := config.Duration("DB_TIMEOUT", 5*time.Second)
apiKey, err := config.Require("SENDGRID_API_KEY")
```

Los `Config` struct de la app (`AppConfig`, `DatabaseConfig`, etc.) **no se
portan** — vogel deliberadamente no define structs de configuración de
aplicación (ver README, sección `config`). Solo se reemplazan los helpers de
lectura/parseo dentro de `Load()`.

### `httpx/response`

- Ambas apps: borrar el uso de `internal/interfaces/http/response/{success.go,error.go}`
  para las funciones que vogel cubre. Las funciones extra locales
  (`JSONWithMessage`, `JSONFail`, `JSONListWithMeta`) no tienen equivalente
  en vogel — quedan locales o se reescriben sobre `response.JSON`/`response.JSONList`.

```go
import "github.com/kafeiih/vogel/httpx/response"

response.JSON(w, http.StatusOK, data)
response.Error(w, r, http.StatusNotFound, response.CodeNotFound, "not found")
response.ValidationError(w, r, fieldErrors)
response.JSONList(w, http.StatusOK, items, total, limit, offset)
```

Sin cambio de firma en las funciones que sí están portadas.

Desde `v0.13.0` las respuestas de error llevan el request ID solo en
`request_id`: la clave `trace_id` (y el campo `TraceID` de `ErrorResponse` y
`ValidationErrorResponse`) ya no existe. Un frontend o un cliente que lea
`trace_id` debe pasar a leer `request_id`, que tiene el mismo valor que el
header `X-Request-Id`.

### `request`

- Ambas apps: borrar `internal/interfaces/http/request/{json.go,validate.go}`.
- go-crucible (requiere `v0.4.0`): `JSONOptional` y los mensajes localizables
  ya están upstream. **Desde `v0.5.0`, `Int64Query` y `BoolQuery` también
  están upstream** (`request.Validator`, mismos nombres y comportamiento que
  el wrapper local) — borrar el wrapper propio
  `internal/interfaces/http/request/validate.go` por completo: ya no queda
  ningún método propio que justifique mantener un `Validator` que envuelve al
  de vogel. `DecimalQuery` se reemplaza por `decimalx.Query` y el `Validate`
  de go-playground por el paquete `validation` — ver las dos secciones
  siguientes. El streaming CSV (`response/csv.go`) sigue quedando local.
- Mensajes en otro idioma: construir un único `*request.Decoder` al arrancar la
  app y usarlo en los handlers. Los campos de `Messages` que se dejan vacíos
  conservan el texto en inglés por defecto. Las funciones de paquete
  (`request.JSON`, `request.NewValidator`, ...) siguen usando los textos en
  inglés, byte a byte iguales a `v0.3.0`.

```go
import "github.com/kafeiih/vogel/request"

if err := request.JSON(w, r, &input); err != nil {
    return
}

v := request.NewValidator()
id := v.UUIDParam(r, "id")
limit := v.IntQuery(r, "limit", 20)
if v.HasErrors() {
    v.WriteErrors(w, r)
    return
}
```

Con mensajes localizados y cuerpo opcional (`v0.4.0`):

```go
// Una vez, al arrancar la app.
dec := request.New(request.WithMessages(request.Messages{
    EmptyBody: "El cuerpo de la solicitud está vacío",
    Required:  func(field string) string { return field + " es obligatorio" },
}))

// En el handler: cuerpo vacío => nil, sin escribir nada, input queda tal como
// se pasó (no se resetea): declararlo en cero dentro del handler.
if err := dec.JSONOptional(w, r, &input); err != nil {
    return
}

v := dec.NewValidator()
v.AddError("amount", "amount debe ser un decimal válido") // parser propio de la app
```

Sin cambio de firma. Nota aparte: go-licencias ya tiene el límite de bytes
correcto (`1_048_576`, sin el typo `1_048_578` mencionado en el punto 5 del
README de vogel) — no requiere ningún ajuste por ese lado.

### `decimalx` (nuevo en `v0.5.0`)

- go-crucible: borrar `pkg/decimalutil/` completo (incluido su
  `guard_test.go`) y el método `DecimalQuery` de
  `internal/interfaces/http/request/validate.go` (que ya debería estar
  borrado por completo, ver la sección `request` de arriba).
- Tabla de correspondencia de nombres — `decimalutil` usaba español,
  `decimalx` usa inglés y separa la escala como parámetro en vez de fijarla
  en 2:

  | `pkg/decimalutil` (borrar) | `decimalx` (reemplazo) |
  |---|---|
  | `Parse(s)` | `Parse(s)` (misma firma y las mismas tres guardas, en el mismo orden) |
  | `ValidarCotas(d)` | `ValidateBounds(d)` |
  | `ValidarMonto(d)` | `ValidateAmount(d, 2)` — la escala 2 (NUMERIC(12,2)/NUMERIC(14,2) en el esquema de crucible) que antes estaba fija en el código pasa a ser el segundo argumento |
  | `ParseMonto(s)` | `ParseAmount(s, 2)` |
  | `ErrFueraDeRango` | `ErrOutOfRange` |
  | `ErrNoParseable` | `ErrNotParseable` |
  | `ErrDemasiadosDecimales` | `ErrTooManyDecimals` |
  | (sin equivalente — cota fija en el código) | `ErrInvalidScale`, `Bounds`/`NewBounds`/`MaxExponentLimit`/`MaxLengthLimit`, para quien necesite una cota o una escala distinta de la de crucible |
  | `Validator.DecimalQuery(r, param)` (wrapper local) | `decimalx.Query(v, r, param)` |

  El comportamiento se conserva byte a byte para los valores por defecto de
  crucible (32 caracteres, exponente `[-8, 8]`, escala 2): rellenar un
  literal con ceros más allá del exponente configurado sigue rechazándose en
  la cota aunque el valor sea exacto a la escala (`"100.500"` se acepta,
  `"100.000000000"` se rechaza), y la cota de `Parse` sobre la longitud del
  STRING sigue siendo más estricta que la de `ValidateBounds` sobre los
  dígitos del COEFICIENTE para un valor con signo.

```go
import "github.com/kafeiih/vogel/decimalx"

// Antes:
d, err := decimalutil.ParseMonto(s)

// Ahora:
d, err := decimalx.ParseAmount(s, 2)
```

```go
// DecimalQuery en el handler:
// Antes (wrapper local sobre decimalutil.Parse):
monto := v.DecimalQuery(r, "monto")

// Ahora:
monto := decimalx.Query(v, r, "monto")
```

- **Guardián estructural**: agregar un test en el paquete raíz (o donde ya
  vivan los tests de arquitectura de la app) que llame a
  `decimalxtest.AssertNoDirectNewFromString`, para que ningún call site nuevo
  vuelva a llamar a `decimal.NewFromString`/`RequireFromString`/
  `NewFromFormattedString` por fuera de `decimalx` — exactamente lo que hacía
  `pkg/decimalutil/guard_test.go` antes de borrarlo:

  ```go
  func TestNoDirectDecimalParsing(t *testing.T) {
      decimalxtest.AssertNoDirectNewFromString(t, ".", "internal", "pkg", "cmd")
  }
  ```

  Recordatorio del propio guardián (ver su doc): no detecta un decimal que
  llega ya construido vía `encoding/json` en un campo tipado
  `decimal.Decimal` (un bulk load, por ejemplo) — ese camino sigue
  necesitando una llamada explícita a `decimalx.ValidateBounds` o
  `decimalx.ValidateAmount`, que el guardián no puede exigir por análisis
  estático.

### `validation` (nuevo en `v0.5.0`)

- Ambas apps: borrar el `var Validate *validator.Validate` + su `init()` de
  `internal/interfaces/http/request/json.go`, y `validationFieldErrors` de
  `internal/interfaces/http/handler/dimension_handler.go:52` (usada en los 8
  call sites de `request.Validate.Struct(in)` de ese archivo, y en cualquier
  otro handler que siga el mismo patrón).

```go
import "github.com/kafeiih/vogel/validation"

// Antes (8 call sites en dimension_handler.go, mismo patrón):
if err := request.Validate.Struct(in); err != nil {
    response.ValidationError(w, r, validationFieldErrors(err))
    return
}

// Ahora:
if !validation.Write(w, r, in) {
    return
}
```

  Para un handler que necesita el mapa de errores para algo más que
  responder (poco común, pero soportado):

  ```go
  fields, err := validation.Struct(in)
  if err != nil {
      // error de programación (in no es un struct, o es nil) — nunca un
      // error de validación del cliente. Logueá err acá si tu handler tiene
      // un logger a mano; validation.Write no loguea nada porque no recibe
      // uno.
      response.Error(w, r, http.StatusInternalServerError, response.CodeInternalError, "no se pudo validar la solicitud")
      return
  }
  if fields != nil {
      response.ValidationError(w, r, fields)
      return
  }
  ```

- Mensajes en español: igual que `request.WithMessages`, construir un
  `*validation.Validator` al arrancar la app y usarlo desde los handlers en
  lugar de las funciones de paquete:

  ```go
  val := validation.New(validation.WithMessages(validation.Messages{
      Required: func(field string) string { return field + " es obligatorio" },
      Min: func(field, param string, kind reflect.Kind) string {
          return field + " debe tener al menos " + param + " caracteres"
      },
  }))

  // en el handler:
  if !val.Write(w, r, in) {
      return
  }
  ```

  Los campos de `Messages` que se dejan en `nil` conservan el texto en
  inglés por defecto, igual que `request.WithMessages`.

- **Reglas de clave y de mensaje a tener en cuenta al migrar structs con
  campos embebidos o `required_if`/`required_with`/etc.**:
  - Un campo embebido (anónimo) SIN tag `json` propio se aplana igual que
    `encoding/json`: `type CrearFacturaRequest struct { Base; Monto string
    ... }` con `Base` sin tag reporta la clave `"id"` (no `"Base.id"` ni
    `"base.id"`), aunque `fe.Namespace()` de go-playground/validator sí
    incluya el segmento `Base` internamente. Con un tag `json` explícito en
    el embebido (`Base json:"base"`) la clave SÍ conserva ese segmento
    (`"base.id"`) — igual que haría `encoding/json` al serializar. Aplica
    también a embebido por puntero, embebido dentro de un struct anidado, y
    embebido dentro de elementos alcanzados con `dive`.
  - Los tags condicionales `required_if`, `required_unless`, `required_with`,
    `required_with_all`, `required_without` y `required_without_all` usan
    `Messages.Required` (el mismo mensaje que `required`), no
    `Messages.Default` — para el cliente, todos significan "este campo es
    obligatorio", sin importar la condición que lo disparó.

#### ⚠️ CAMBIO VISIBLE PARA EL CLIENTE

Hoy, un fallo de validación en cualquiera de los 8 call sites de
`dimension_handler.go` (y cualquier otro handler con el mismo patrón)
responde con una única clave `"validation"` que contiene el texto crudo del
error de Go — nombres de struct y de campo de Go incluidos, en inglés, sin
posibilidad de traducirlo:

```json
{
  "validation": "Key: 'CrearProveedorRequest.Nombre' Error:Field validation for 'Nombre' failed on the 'required' tag"
}
```

Con `validation.Write` (o `response.ValidationError` + `validation.Struct`),
la misma falla responde con el sobre estándar de `httpx/response` y una
clave por CAMPO JSON, en vez de un único string:

```json
{
  "success": false,
  "message": "Validation failed",
  "code": "VALIDATION_ERROR",
  "fields": {
    "nombre": "nombre is required"
  }
}
```

(`"nombre is required"` es el texto en inglés de `DefaultMessages`; con
`WithMessages` la app lo reemplaza por el texto en español que prefiera, por
ejemplo `"nombre es obligatorio"`.) Cualquier cliente que hoy parsea el
string `"validation"` con una expresión regular o lo muestra tal cual en una
UI deja de funcionar apenas se despliega este cambio — coordinar con el
frontend antes de migrar cualquier handler que use este patrón, no solo
avisar después.

### `reqctx`

Reemplaza `internal/interfaces/http/middleware/request_info.go` en ambas
apps (mismo archivo y ubicación en ambas). Cambia el paquete de origen, no
la forma de uso — pero el request ID pasa a vivir en `reqctx`, no en una
clave que posee `logger` o `middleware`:

```go
import "github.com/kafeiih/vogel/reqctx"

// Antes: RequestInfoFromContext(ctx) definido localmente en middleware
info, ok := reqctx.RequestInfoFromContext(ctx)
id := reqctx.RequestIDFromContext(ctx)
```

El middleware que escribe estos valores pasa a ser
`httpx/middleware.RequestContext` (ver sección de middleware más abajo), que
reemplaza al `RequestInfoMiddleware` local.

### `logger`

Reemplaza `pkg/logger/logger.go` en ambas apps. Cambio de comportamiento
relevante: el `logger` local llama a `middleware.GetReqID(ctx)` de **chi**
directamente (`pkg/logger/logger.go:64`, función `getRequestID`); el
`logger` de vogel lee el ID de request desde `reqctx` en su lugar (no conoce
chi). Esto obliga a que `httpx/middleware.RequestContext` esté montado
*antes* de cualquier punto donde se llame `Logger.WithContext` — de lo
contrario el ID de request no aparece en las líneas de log.

```go
import "github.com/kafeiih/vogel/logger"

log := logger.New(env, os.Stdout)
log = log.WithContext(ctx) // ahora lee reqctx, no chi directamente
```

### `pgxtx`

Reemplaza `internal/infrastructure/repository/tx.go` en ambas apps. Los
wrappers específicos locales (`AuditDB(ctx)`, `DB(ctx)` en go-crucible) no
tienen equivalente directo — son atajos sobre `pgxtx.DBFromContext`, se
reescriben como funciones propias de la app que llaman a `pgxtx.DBFromContext`
en vez de a la función privada local.

```go
import "github.com/kafeiih/vogel/pgxtx"

txManager := pgxtx.NewPgxTxManager(pool)
err := txManager.WithTx(ctx, func(txCtx context.Context) error {
    db := pgxtx.DBFromContext(txCtx, pool)
    return repo.Create(txCtx, db, entity)
})
```

Sin cambio de firma. Mejora incluida (punto 2 del README de vogel):
`WithTx` ahora revierte la transacción ante un panic dentro del callback en
vez de dejarla filtrada.

### `storage` + `storage/s3`

Reemplaza `internal/domain/storage/storage.go` +
`internal/infrastructure/storage/{s3.go,registry.go}` en ambas apps.

```go
import (
    "github.com/kafeiih/vogel/storage"
    "github.com/kafeiih/vogel/storage/s3"
)

s3Storage, err := s3.NewS3Storage(s3.Config{
    Bucket: cfg.Storage.Bucket,
    Region: cfg.Storage.Region,
    // ...
}, logger)
```

Sin cambio de firma para quien llama — `Config`, `Upload`, `Download`,
`Delete`, `PresignedGetURL`, `PresignedPutURL` coinciden con lo local en ambas
apps. Un tipo propio que implemente `storage.Storage` (un fake de tests, por
ejemplo) debe agregar el parámetro variádico `opts ...storage.PresignPutOption`
a `PresignedPutURL`. Una expiración mayor que `s3.Config.MaxPresignExpiry`
(1 h por defecto) ahora devuelve `storage.ErrPresignExpiryTooLong`.

### `notification` + `notification/smtp` + `notification/sendgrid`

Reemplaza `internal/domain/notification/notification.go` +
`internal/infrastructure/notification/{smtp.go,sendgrid.go}` en ambas apps.

```go
import (
    "github.com/kafeiih/vogel/notification"
    "github.com/kafeiih/vogel/notification/smtp"
)

notifier, err := smtp.NewSMTPNotifier(smtp.Config{
    Host: cfg.SMTP.Host,
    Port: cfg.SMTP.Port,
    // ...
}, defaultFrom, logger)
```

Sin cambio de firma. `notification/smtp` documenta explícitamente el
dial-per-`Send` (una conexión nueva por envío) en vez de mantener un pool —
mismo comportamiento que el `go-mail` local ya tenía, ahora documentado en
lugar de contradicho por el ADR original (punto 3 del README de vogel).

### `httpx/middleware` — sin cambio de firma

`Recovery`, `RateLimitJSON`, `SecurityHeaders`, `StructuredLogger` se
reemplazan sin diff de llamada:

```go
import "github.com/kafeiih/vogel/httpx/middleware"

router.Use(middleware.Recovery(logger))
router.Use(middleware.RateLimitJSON())
router.Use(middleware.SecurityHeaders)
router.Use(middleware.StructuredLogger(logger.Logger))
router.Use(middleware.RequestContext) // reemplaza request_info.go local
```

`RequestContext` reemplaza directamente al `RequestInfoMiddleware` local —
ver sección `reqctx` arriba.

### `httpx/middleware.NewMetrics`

Ver «Cambios de firma que rompen», punto 6.

### `auth` + `auth/zitadel`

No hay un archivo local que borrar 1:1 (ver nota en la tabla de
correspondencia) — hay que **extraer** la lógica de adaptador que hoy vive
mezclada dentro del middleware:

- go-crucible: la lógica de introspección Zitadel vive dentro de
  `internal/interfaces/http/middleware/auth.go` (`zitadelAuthJSON`,
  `UserFromContext`, `extractOrgID`, `extractRoles`). Se reemplaza
  completamente por `auth/zitadel.Authenticator` + `httpx/middleware.Authenticate`.
- go-licencias: ya tiene un archivo de infraestructura separado,
  `internal/infrastructure/auth/zitadel.go` (`NewZitadelAuthorizer`), más
  cercano en forma al adaptador de vogel — pero tampoco implementa el puerto
  `auth.Authenticator`, solo expone el `*authorization.Authorizer` crudo del
  SDK.

```go
import (
    "github.com/kafeiih/vogel/auth/zitadel"
    "github.com/kafeiih/vogel/httpx/middleware"
)

authenticator, err := zitadel.New(ctx, zitadel.Config{
    Issuer:   cfg.Zitadel.Issuer,
    ClientID: cfg.Zitadel.ClientID,
})
if err != nil {
    return fmt.Errorf("creating zitadel authenticator: %w", err)
}

router.Use(middleware.Authenticate(authenticator, logger.Logger, authMessages))
```

`UserFromContext` local se reemplaza por `auth.FromContext(ctx)` (retorna
`*auth.Principal{UserID, Username, Roles}`, no el `UserContext` local con
`Email`, `Subject`, `OrgID` — esos tres campos no tienen equivalente en
`auth.Principal` y se pierden si algún handler los usa; revisar sitios de
uso de `UserContext.Email`/`.Subject`/`.OrgID` antes de migrar). Borrar
`extractOrgID` — la multi-tenencia por `org_id` fue eliminada en vogel por
no haber funcionado nunca (punto 11 del README de vogel).

### `authz` + `authz/cerbos`

Reemplaza `internal/domain/authz/authz.go` +
`internal/infrastructure/authz/cerbos.go` en ambas apps (mismas rutas en
ambas). `Checker.IsAllowed` conserva su firma exacta; el CONSTRUCTOR cambia
de nombre y pasa a recibir un struct de configuración:

```go
import (
    "github.com/kafeiih/vogel/authz"
    "github.com/kafeiih/vogel/authz/cerbos"
    "github.com/kafeiih/vogel/httpx/middleware"
)

// Antes: NewCerbosChecker(host string, useTLS bool) (*CerbosChecker, error)
checker, err := NewCerbosChecker(cerbosHost, useTLS)

// Ahora: New(cfg Config) (*Checker, error), con Config{Host, Plaintext}.
// TLS es el valor por defecto; Plaintext: true lo desactiva (solo para un
// Cerbos local). Antes de la versión sin UseTLS: UseTLS: useTLS.
checker, err := cerbos.New(cerbos.Config{Host: cerbosHost, Plaintext: !useTLS})

router.With(middleware.RequirePermission(checker, "invoices:invoice", "read", logger.Logger, authMessages))
```

Sin cambio de firma en `Checker.IsAllowed`. Cambia el mapeo de errores del
checker a HTTP — ver el punto siguiente y «Cambios de firma que rompen»,
punto 3: go-crucible mapeaba un error del checker a 500
(`"Error en la verificación de permisos"`), go-licencias a 403 (DEC-08,
`"No tenés permisos para realizar esta acción"`); ambos pasan a 503.

### `access` (nuevo — sin equivalente en go-crucible ni go-licencias)

Ninguno de los dos sistemas de origen tenía un chequeo de autorización por
instancia: si un handler necesitaba comparar el dueño o el estado de la
entidad contra el principal, lo hacía a mano, llamando directamente al
`checker.IsAllowed` de turno con lo que tuviera a mano, sin el mapeo de
errores 401/403/503 que `RequirePermission` ya le daba a cualquier otra
ruta. `access.Guard` es ese chequeo hecho puerto, para llamarse desde el
handler después de cargar la entidad — ver `docs/WIRING.md` §2, sección "El
chequeo por instancia". No es obligatorio adoptarlo: una ruta que ya le
alcanza con el chequeo grueso de `RequirePermission` no gana nada
cambiándolo. Adóptelo sólo en las rutas donde hoy exista ese chequeo manual
post-carga, reemplazándolo por:

```go
import "github.com/kafeiih/vogel/access"

guard := access.New(checker) // o access.New(checker, access.WithPrincipalAttributes(fn))

// en el handler, después de cargar la entidad:
if err := guard.Check(r.Context(), authz.Resource{
    Kind: "invoices:invoice",
    ID:   invoice.ID.String(),
    Attr: map[string]any{"status": invoice.Status},
}, "approve"); err != nil {
    if middleware.WriteAccessError(w, r, err, logger.Logger) {
        return
    }
}
```

Si la ruta monta el chequeo grueso con el mismo `Guard`, cambie
`RequirePermission(checker, ...)` por `RequireAccess(guard, ...)` en el
router — `RequirePermission` sigue existiendo sin cambios de firma para
las rutas que no necesitan un `Guard` compartido.

### `audit`

Reemplaza `internal/domain/audit/audit.go` +
`internal/application/audit/recorder.go` en ambas apps. Ver «Cambios de
firma que rompen», puntos 2, 7 y 8, para el diff completo de `Record` y
`Filters`.

```go
import "github.com/kafeiih/vogel/audit"

recorder := audit.NewRecorder(auditRepo)
err := recorder.Record(ctx, db, audit.SourceHTTP, audit.ActionCreate, "invoice", inv.ID.String(),
    audit.WithSubject(inv),
)
```

### `audit/postgres`

Reemplaza `internal/infrastructure/repository/audit_postgres.go` en ambas
apps.

```go
import "github.com/kafeiih/vogel/audit/postgres"

repo := postgres.NewRepository(pool)
```

Cambio relevante para go-crucible: `buildWhereClause` local no filtra por
`resource_id` porque su `Filters` no tiene ese campo — al adoptar
`vogel/audit/postgres.Repository`, el filtro por `resource_id` funciona
automáticamente sin escribir SQL adicional (viene con el paquete).

### `audit/migrations`

Reemplaza `internal/infrastructure/database/migrations/001_create_audit_log.sql`
en ambas apps — el contenido es idéntico byte a byte entre go-bluprint,
go-crucible y go-licencias (según el README de vogel), así que no hay
riesgo de una migración de esquema divergente. Nota: la migración de
go-crucible habilita la extensión `pg_trgm` al tope del archivo — verificar
que `audit/migrations.FS()` de vogel también la incluye antes de retirar el
archivo local, para no perder esa dependencia si otra migración de
go-crucible la asume ya habilitada.

Ver «Ejecutar las migraciones de la librería junto a las de la aplicación»
en el README de vogel para el patrón completo con `migrate.Options.TableName`.

Desde `003` y `004`, `audit_log` es una tabla particionada por año: ver «10. `audit_log`
pasa a estar particionada por año» más arriba para una base con datos.

### `audit/httpx`

Reemplaza `internal/application/audit/{dto.go,queries.go}` +
`internal/interfaces/http/handler/audit_handler.go` en ambas apps. Borra
`Queries` por completo (ver «Cambios de firma que rompen», punto 2).

Si la app **no** necesita mantener sus propias anotaciones de Swagger sobre
`/audit`, monta el `Handler` de vogel directamente:

```go
import "github.com/kafeiih/vogel/audit/httpx"

handler, err := httpx.NewHandler(auditRepo, logger.Logger, httpx.WithMessages(httpx.Messages{
    ListFailed: "No se pudo listar las entradas de auditoría",
    NotFound:   "Entrada de auditoría no encontrada",
    GetFailed:  "No se pudo obtener la entrada de auditoría",
}))

router.Get("/audit", handler.List)
router.Get("/audit/{id}", handler.GetByID)
```

Si la app **sí** necesita sus anotaciones de Swagger propias (el caso de
ambos repos hoy — go-crucible tiene anotaciones completas en `List` y
`GetByID`, go-licencias también, incluyendo `@Param resource_id` en
go-licencias) — **no montés el `Handler` de vogel**: las anotaciones de
swaggo se leen de los comentarios sobre la función handler concreta de la
app, así que un `Handler` importado de otro módulo no puede llevarlas.
Escribí un handler propio delgado que reutiliza el parseo y el mapeo de
vogel. (Con un contrato OpenAPI en lugar de anotaciones, el handler propio
implementa las operaciones del servidor generado con `vogel/httpx/openapi`;
`examples/boilerplate` lo hace así.)

```go
package handler

import (
    "net/http"

    "github.com/kafeiih/vogel/audit"
    "github.com/kafeiih/vogel/audit/httpx"
    "github.com/kafeiih/vogel/httpx/response"
    "github.com/kafeiih/vogel/request"
)

type AuditHandler struct {
    repo   audit.Repository
    logger *slog.Logger
}

func NewAuditHandler(repo audit.Repository, logger *slog.Logger) *AuditHandler {
    return &AuditHandler{repo: repo, logger: logger}
}

// List godoc
//
//	@Summary		Lista entradas de auditoría
//	@Tags			audit
//	@Produce		json
//	@Param			actor_id			query		string	false	"Filtrar por actor"
//	@Param			resource_type		query		string	false	"Filtrar por tipo de recurso"
//	@Param			resource_id			query		string	false	"Filtrar por ID de recurso (formato UUID)"	Format(uuid)
//	@Param			operation_category	query		string	false	"Filtrar por categoría de operación"	Enums(create,update,delete,execute)
//	@Param			status				query		string	false	"Filtrar por estado"	Enums(success,failed,partial,noop)
//	@Param			limit				query		int		false	"Límite de resultados"	default(20)
//	@Param			offset				query		int		false	"Desplazamiento"	default(0)
//	@Success		200	{object}	response.ListResponse
//	@Router			/audit [get]
func (h *AuditHandler) List(w http.ResponseWriter, r *http.Request) {
    v := request.NewValidator()
    filters := httpx.FiltersFromRequest(v, r)
    if v.HasErrors() {
        v.WriteErrors(w, r)
        return
    }

    entries, total, err := h.repo.List(r.Context(), filters)
    if err != nil {
        h.logger.Error("listing audit entries", "error", err)
        response.Error(w, r, http.StatusInternalServerError, response.CodeInternalError, "No se pudo listar las entradas de auditoría")
        return
    }

    response.JSONList(w, http.StatusOK, httpx.ToResponseList(entries), total, filters.Limit, filters.Offset)
}
```

Este es exactamente el patrón que ambos repos necesitan: reusar
`httpx.FiltersFromRequest` y `httpx.ToResponse`/`ToResponseList` sin
duplicar el parseo ni el mapeo, mientras el handler concreto (con sus
anotaciones swaggo) sigue siendo propio de la app. Las rutas y su prefijo
(`/audit`, etc.) también siguen siendo decisión de cada app — vogel no
las registra.

### `worker.Config` (reemplaza `config.WorkerConfig` local)

Ver «Cambios de firma que rompen», punto 1, para la conversión de
`config.WorkerConfig` local a `worker.Config` de vogel.

### `postgres`

Reemplaza `internal/infrastructure/database/postgres.go`
(`NewPostgresPool`) en ambas apps. Cambia el nombre del constructor:

```go
import "github.com/kafeiih/vogel/postgres"

// Antes: database.NewPostgresPool(ctx, cfg, logger)
pool, err := postgres.NewPool(ctx, postgres.Config{
    URL:                             cfg.Database.URL,
    MaxConns:                        cfg.Database.MaxConns,
    RequireTLS:                      cfg.Database.RequireTLS,
    StatementTimeout:                30 * time.Second,
    LockTimeout:                     5 * time.Second,
    IdleInTransactionSessionTimeout: 60 * time.Second,
    AfterConnect: func(ctx context.Context, conn *pgx.Conn) error {
        // registrar el codec pgx-shopspring-decimal, como hacía el constructor local
        return RegisterDecimalCodec(conn)
    },
}, logger.Logger)
```

Importante: el `AfterConnect` del `Config` local de go-crucible registraba
el codec `pgx-shopspring-decimal` inline dentro de `NewPostgresPool`; en
vogel, ese hook pasa a ser un campo explícito de `Config.AfterConnect` — hay
que portar esa llamada al closure, como en el ejemplo de arriba, o el codec
deja de registrarse silenciosamente.

Ver «Cambios de firma que rompen», punto 6, para `NewPoolMetricsCollector`.

### `migrate`

Reemplaza `internal/infrastructure/database/migrate/{runner.go,logger.go}`
en ambas apps. **La firma cambia y rompe la compilación** — ver el punto 9 de
«Cambios de firma que rompen»:

```go
import "github.com/kafeiih/vogel/migrate"

// Antes: el fs.FS era implícito (un embed a nivel de paquete) y existía una
// variante UpFS aparte para pasarlo.
err := migrate.Up(ctx, dbURL)

// Ahora: el fs.FS es un argumento obligatorio y UpFS no existe.
err := migrate.Up(ctx, dbURL, appMigrationsFS)
```

Diferencia de comportamiento: `migrate` de vogel toma un advisory lock de
PostgreSQL a nivel de sesión (`goose.WithSessionLocker`) que el runner local
de ninguna de las dos apps tomaba — ver punto 10 del README de vogel. No
requiere cambios de código, pero sí verificar que ninguna infraestructura de
despliegue (init container, pipeline de CI) dependía de que dos corridas de
migración concurrentes pudieran competir sin bloquearse.

### `worker`

Reemplaza `internal/domain/worker/worker.go` +
`internal/infrastructure/worker/{river.go,schema.go}` en ambas apps. Ver
«Cambios de firma que rompen», punto 1, para el diff completo de
`NewRiverQueue`.

```go
import "github.com/kafeiih/vogel/worker"

if err := worker.EnsureSchema(ctx, pool, cfg.Worker.Schema); err != nil {
    return err
}

queue, err := worker.NewRiverQueue(pool, workers, worker.Config{
    Schema:            cfg.Worker.Schema,
    DefaultMaxWorkers: cfg.Worker.DefaultMaxWorkers,
    Queues:            cfg.Worker.Queues,
}, logger.Logger)
```

Los jobs de negocio (`internal/application/jobs/*` — incluido
`MPSyncWorker`/`MPSyncJobArgs` en go-crucible, `SendEmailWorker` en ambas)
**no se migran**: quedan tal cual en cada app, registrados vía
`river.AddWorker(workers, &MyWorker{})` como siempre. Solo se reemplaza la
infraestructura de cola (`Queue`, `RiverQueue`, `Migrate`, `EnsureSchema`).

### `workflow` (capacidad nueva, no es paso de migración)

`workflow` + `workflow/postgres` + `workflow/migrations` no reemplazan
código existente en ninguno de los dos repos — no hay `internal/domain/workflow`
ni tabla `workflow_case` en ninguna de las dos apps hoy. Es un motor de
BPM/workflow genérico disponible para adoptar cuando la app lo necesite,
independiente de esta migración: `Definition` (nodos, transiciones,
guardas), `Case`, `Event`, y el puerto `Repository`
(`workflow/postgres.Repository`: `Create`, `GetByID`, `GetByExternalID`,
`Update`, `AppendEvent`, `ListEvents`, `ListWorkItems`,
`AdvanceLastSeq`, `ListParticipated`, `ListEventDigests` y los métodos de
tokens y scopes). Su migración de
esquema propia (`001_create_workflow.sql` a `012_workflow_scope_lineage.sql`, tabla de versión
`workflow_db_version`) se aplica solo si la app decide usarlo — no es parte
de la migración del código duplicado existente.

#### Actualizar un consumidor de `workflow` a la versión con trazabilidad

Para una app que ya usa `workflow`, esta versión cambia el esquema y el
puerto `Repository`. El detalle de cada cambio está en el CHANGELOG
(`[0.18.0]`); esta es la lista de pasos.

1. **Migraciones antes que binarios.** Aplicar `004` a `007` de
   `workflow/migrations` y recién después arrancar los binarios nuevos, todos
   juntos: un binario anterior a la `004` no avanza `workflow_case.last_seq`,
   y uno nuevo contra una base sin la `007` falla en cada evento. La `006` crea
   su índice con `CREATE INDEX CONCURRENTLY`, fuera de transacción; si queda
   un índice inválido, la receta está en su cabecera.
2. **Reparar casos que escribió un binario viejo.** Si un binario anterior
   agregó eventos después de la `004`, el siguiente evento de ese caso falla
   con `workflow.ErrConflict`. Volver a correr el relleno de la `004`:

   ```sql
   UPDATE workflow_case c SET last_seq = COALESCE((SELECT MAX(e.seq) FROM workflow_event e WHERE e.case_id = c.id), 0);
   ```

3. **Tests sobre una base nueva.** Desde la `005`, `workflow_event` es sólo
   de agregado: un test que limpiaba con `DELETE` o `TRUNCATE` debe usar una
   base nueva por test o hacer rollback de una transacción.
4. **Repositorio propio o fake.** `Repository` cambia: `Update` recibe
   `expectedLastSeq`, `GetByExternalID` recibe `tenant`, y se suman
   `AdvanceLastSeq`, `ListParticipated` y `ListEventDigests`; `AppendEvent`
   guarda el `Seq` que recibe y devuelve `PrevDigest`/`Digest`. Quien usa
   `workflow/postgres.Repository` no tiene que hacer nada.
5. **Actor estructurado.** Reemplazar `ActorID: id` por
   `Actor: workflow.Actor{Kind: workflow.ActorHuman, ID: id}` en `OpenInput`
   y `MoveInput`, y `Claim`/`Release` por `ClaimWith`/`ReleaseWith` cuando
   el actor no es una persona. Leer `Event.Actor.ID` en vez de
   `Event.ActorID`.
6. **Registrar los movimientos rechazados.** Cuando `Move` falla con un
   error que `workflow.FailureKindOf` reconoce, hacer rollback y registrar el
   rechazo en una transacción nueva con `Engine.RecordFailure`, como
   `examples/boilerplate` en `process.Service.Submit`:

   ```go
   if kind, ok := workflow.FailureKindOf(err); ok {
       rerr := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
           _, err := engine.RecordFailure(ctx, tx, workflow.FailureInput{
               CaseID: caseID, Actor: actor, Action: action, Kind: kind,
           })
           return err
       })
       if rerr != nil {
           return errors.Join(err, rerr)
       }
   }
   ```

7. **Verificar la cadena.** `Engine.VerifyChain(ctx, db, caseID)` detecta un
   evento alterado o quitado. Para detectar también una reescritura completa,
   guardar fuera de la base el `Digest` del último evento de cada caso (una
   exportación, un log firmado) y compararlo.

#### De un estado a tokens

Desde esta versión un caso puede tener ramas en paralelo: su estado vive en
tokens (`workflow_token`) agrupados en scopes (`workflow_scope`), y
`Case.State`, `Case.AssignedTo` y `Case.DeadlineAt` pasan a ser proyecciones.
Una definición sin `NodeParallel`/`NodeInclusive` se comporta exactamente como
antes: su caso tiene un único token cuyo id es el del caso. El detalle está en
el CHANGELOG (`[0.19.0]`); estos son los pasos.

1. **Detener los binarios viejos, migrar y arrancar los nuevos, todos
   juntos.** La `008_workflow_tokens.sql` crea las tablas, agrega
   `workflow_event.token_id`/`scope_id` y materializa un scope raíz y un token
   raíz por caso existente. Un despliegue escalonado **no es seguro**: un
   binario anterior mueve el caso sin mover su token, y los dos quedan
   desalineados. Como con la `003`, primero se reemplazan todos los binarios.
   La `008` construye un índice único sobre `workflow_event` dentro de su
   transacción y bloquea los agregados mientras dura; en una tabla grande,
   aplicarla en una ventana de mantención. Su `Down` sólo es seguro si
   ningún caso se bifurcó: con casos en paralelo pierde el estado de las
   ramas.
2. **Rellenar la elegibilidad de los tokens migrados.** La `008` no puede
   saber la posición y unidad de un nodo (viven en la `Definition`, no en
   SQL), así que los tokens migrados no calzan con `InboxFilter.Eligibility`
   hasta que su caso se vuelve a escribir. Llamar una vez por caso abierto,
   con los binarios nuevos ya arriba:

   ```go
   wrote, err := engine.RefreshEligibility(ctx, tx, caseID)
   ```

   `InboxFilter.States` sí calza con los tokens migrados desde el primer
   momento.
3. **El inbox devuelve `WorkItem`.** `Engine.Inbox` devuelve
   `[]workflow.WorkItem{Case, Token}`, uno por token activo; `States`,
   `AssignedTo`, `Unassigned` y `Overdue` se aplican al token y la página
   cuenta tokens, no casos. Mostrar `item.Token.Node` y
   `item.Token.AssignedTo`, y guardar `item.Token.ID` para actuar sobre él.
   En vez de traer una página y filtrar por posición en la aplicación (lo
   que corta la página y llama al resolvedor una vez por caso), pasar las
   `(posición, unidad)` que la persona ocupa en `InboxFilter.Eligibility`,
   como `process.Service.Inbox` en `examples/boilerplate`.
4. **Actuar sobre un token.** `MoveInput.TokenID`, `ClaimInput.TokenID` y
   `ReleaseInput.TokenID` nombran el token; en cero significan "el único
   token activo" y fallan con `workflow.ErrTokenRequired` si hay varios.
   `Available`/`EligibilityFor` tienen sus variantes por token
   (`AvailableFor`, `EligibilityForToken`). Leer `Case.State` sólo para casos
   sin ramas: vale `""` mientras el caso corre en paralelo.
5. **Repositorio propio o fake.** `Repository` cambia `ListByEligibility` por
   `ListWorkItems` y suma `CreateScope`, `UpdateScope`, `ListScopes`,
   `CreateToken`, `UpdateToken` y `ListTokens`. Quien usa
   `workflow/postgres.Repository` no tiene que hacer nada.
6. **Nuevo estado `cancelled`.** `Engine.Cancel` deja el caso en
   `workflow.StatusCancelled`: un `switch` sobre `Case.Status` debe
   contemplarlo. `Move`, `Claim` y `Cancel` sobre un caso cancelado fallan con
   `ErrCaseClosed`.
7. **Eventos y efectos.** Cada evento nuevo lleva `TokenID`/`ScopeID`
   (`CurrentEventSchema` pasa a 3; los eventos anteriores se leen como el
   token raíz), y `action.Args`/`action.Run` llevan el `TokenID` del evento
   que causó el efecto. La cadena de la `007` no cubre esas dos columnas.

#### Políticas de join y reglas de asignación

Una `Definition` sin `JoinPolicy` ni `AssignRule` se comporta igual que antes, y adoptarlas
es opcional. Lo único obligatorio al actualizar es la migración.

1. **Aplicar la `011_workflow_token_outcome.sql` antes de arrancar los binarios nuevos**,
   porque el repositorio escribe la columna `workflow_token.outcome`. Es nula, sin
   relleno, así que agregarla no reescribe la tabla.
2. **Reemplazar todos los binarios juntos.** `CurrentEventSchema` pasa a 5 en todo evento
   nuevo, también en casos sin política, y un binario anterior falla con
   `workflow.ErrUnsupportedEventSchema` al leer un caso que el nuevo ya tocó. Por lo mismo,
   volver a la versión anterior deja esos casos sin leer: si algo falla, corregir hacia
   adelante.
3. **Correr el `Down` de la `011` sólo sin rondas abiertas.** Quita una columna que los
   binarios actuales necesitan, así que fallan al escribir tokens hasta que vuelva, y
   borra las respuestas de los tokens que esperan en un join con política. Al aplicar la
   `011` de nuevo, esas rondas fallan con `workflow.ErrInvalidOutcome` en cada voto. Las
   respuestas siguen en los eventos `waiting`, y se restauran así:

   ```sql
   UPDATE workflow_token t SET outcome = e.detail->>'outcome'
   FROM workflow_event e
   WHERE e.token_id = t.id AND e.kind = 'waiting' AND t.status = 'waiting'
     AND t.outcome IS NULL AND e.detail ? 'outcome';
   ```

Un `Repository` propio no cambia de interfaz, pero debe persistir `Token.Outcome`. Un
consumidor con `workflow/postgres.Repository` no tiene que hacer nada. Cómo se declaran las
políticas y las reglas está en la [guía de `workflow`](workflow.md#políticas-de-join).

#### Linaje de ramas

`Scope.SplitToken` y `Scope.JoinToken` son opcionales de usar, pero la migración no.

1. **Aplicar la `012_workflow_scope_lineage.sql` antes de arrancar los binarios nuevos**,
   porque el repositorio lee y escribe `workflow_scope.split_token` y `join_token`. Son
   nulas, y la migración las rellena desde los eventos `split` y `joined`.
2. **Volver a correr el relleno si un binario anterior siguió escribiendo** después de la
   migración: sus scopes quedan sin los dos valores. Las sentencias sólo completan los
   `NULL`, así que se pueden correr cuantas veces haga falta:

   ```sql
   UPDATE workflow_scope s SET split_token = e.token_id
   FROM workflow_event e
   WHERE e.kind = 'split' AND e.case_id = s.case_id
     AND e.detail->>'scope' = s.id::text
     AND s.split_token IS NULL AND e.token_id IS NOT NULL;

   UPDATE workflow_scope s SET join_token = e.token_id
   FROM workflow_event e
   WHERE e.kind = 'joined' AND e.scope_id = s.id
     AND s.join_token IS NULL AND e.token_id IS NOT NULL;
   ```

3. **El `Down` de la `012` borra las columnas y sus valores**, y los binarios actuales
   fallan al leer scopes hasta que vuelvan. Aplicar la `012` de nuevo reconstruye los
   valores desde los eventos, que `workflow_event` conserva.

El relleno de `split_token` recorre `workflow_event` sin índice, así que en una tabla
grande puede tardar. Sólo lee, así que no bloquea a quien agrega eventos.

Un `Repository` propio no cambia de interfaz, pero debe persistir `Scope.SplitToken` y
`Scope.JoinToken`, y `UpdateScope` debe escribir `JoinToken`. Cómo se usa el linaje está
en la [guía de `workflow`](workflow.md#linaje-de-una-rama).

### `action/migrations` (conjunto nuevo, opcional)

`action/migrations` es un conjunto de migraciones nuevo, con su propia tabla
de versión `action_db_version` (`migrations.DefaultTableName`). Como todo
conjunto de `vogel`, numera desde `001`, así que no puede compartir tabla con
`goose_db_version`, `vogel_db_version`, `workflow_db_version` ni
`document_db_version`: se pasa a `migrate.Up` con
`migrate.Options{TableName: migrations.DefaultTableName}`, igual que los demás.
`001_create_action_attempt.sql` crea `action_attempt`, de sólo agregado (los
mismos triggers y SQLSTATE 23001 que `audit_log`).

Sólo hace falta si el worker escribe el registro de intentos con
`action.WithAttemptLog(pool)`; sin esa opción, `action.Worker` no escribe nada
y la tabla no se usa. Aplicar la migración antes de desplegar el worker con la
opción: sin la tabla, cada intento falla al escribir su fila (el trabajo no
falla; el error se registra y suma en `vogel_action_attempt_log_errors_total`).
Con roles separados, el rol del worker necesita `SELECT, INSERT` sobre
`action_attempt` y `SELECT` sobre `action_db_version`.

### `idempotency/migrations` (conjunto nuevo, opcional)

`idempotency/migrations` es otro conjunto nuevo, con su propia tabla de
versión `idempotency_db_version` (`migrations.DefaultTableName`): se pasa a
`migrate.Up` con `migrate.Options{TableName: migrations.DefaultTableName}`,
igual que los demás. `001_create_idempotency_key.sql` crea
`idempotency_key`. A diferencia de `audit_log` y `action_attempt`, no es de
sólo agregado: el almacenamiento actualiza el estado de cada clave y borra
las vencidas.

Sólo hace falta si la aplicación usa `idempotency/postgres.Store.Do` o el
middleware de `idempotency/httpx`. Aplicarla antes de desplegar el binario
que los usa. Con roles separados, el rol de la aplicación necesita
`SELECT, INSERT, UPDATE, DELETE` sobre `idempotency_key` y `SELECT` sobre
`idempotency_db_version`. Programar `Store.DeleteExpired` en un trabajo
periódico (por ejemplo, uno de River cada hora) para que la tabla no crezca
sin límite.

## Verificación posterior

Después de migrar cada paquete (o cada tanda, según el orden recomendado):

1. **Build**: el compilador es la primera red de seguridad para todo cambio
   de firma.

   ```bash
   go build ./...
   ```

2. **Tests**: correr la suite completa, prestando atención a los tests que
   ejercitan mensajes de error en español (van a fallar hasta que se pase
   `WithAuthMessages`/`WithMessages` con el texto esperado) y a los que
   llaman `Recorder.Record` directamente (van a fallar en compilación hasta
   agregar `Source`).

   ```bash
   go test ./...
   ```

   Para los paquetes que tocan base de datos (`audit/postgres`, `postgres`,
   `migrate`, `worker`), correr también los tests de integración contra una
   base de datos real de staging antes de dar la migración por terminada —
   vogel los cubre con tests de integración propios, pero el wiring
   específico de cada app (nombres de schema, tablas de versión) no está
   cubierto por esos tests.

3. **`go list -deps` — confirmar que no quedó código duplicado importado en
   paralelo**. Después de borrar un archivo local, verificar que ningún otro
   punto de la app siga importando el paquete interno que se intentó
   reemplazar:

   ```bash
   # No debería haber ningún import de internal/domain/audit una vez
   # completada la migración de audit:
   go list -deps ./... | grep -i "go-crucible/internal/domain/audit" || echo "sin duplicados"

   # Confirmar que vogel/audit sí aparece:
   go list -deps ./... | grep "kafeiih/vogel/audit"
   ```

   Repetir por cada paquete migrado (`internal/domain/worker`,
   `internal/infrastructure/repository/tx.go` → `pgxtx`, etc.). Un resultado
   no vacío en el primer `grep` significa que quedó un import residual —
   típicamente un archivo que no se terminó de borrar, o un test que todavía
   referencia el tipo local viejo.

## Qué NO migrar

- **Jobs de negocio** (`internal/application/jobs/*`): el andamiaje de cola
  es compartible (`worker.Queue`, `RiverQueue`), el negocio que corre
  adentro de cada job no. `MPSyncWorker`, `SendEmailWorker`, y cualquier
  otro `river.Worker` concreto quedan en cada app.
- **`cmd/`**: binarios de entrada (`cmd/api`, `cmd/worker`), scaffolding de
  arranque, parseo de flags — específico de cada app.
- **Rutas** (registro en `router.go`, sin prefijo de versión: la versión la publica el proxy inverso): vogel
  deliberadamente no las define, ver «Todavía no está acá» en el README de
  vogel.
- **Anotaciones de Swagger**: se leen de los comentarios sobre la función
  handler concreta de cada app — no se pueden mover a una librería
  compartida. Ver el patrón de handler propio delgado en la sección
  `audit/httpx` arriba.
- **Migraciones SQL propias de la app** (todo lo que no sea
  `audit/migrations` o `workflow/migrations`): las tablas de negocio de cada
  app siguen siendo responsabilidad de cada app, corridas con su propio
  conjunto de migraciones y su propia tabla de versión de goose por defecto
  (`goose_db_version`).
- **Structs de configuración de aplicación** (`AppConfig`, `DatabaseConfig`,
  `WorkerConfig`, etc.): vogel expone primitivas de lectura (`config.String`,
  `config.Int`, ...), no los structs que cada app arma con ellas.
- **`Filters` locales con campos extra**: si alguna app tiene un campo de
  filtro de auditoría propio que no está en `vogel/audit.Filters`, no hay
  forma de portarlo sin extender el struct de vogel — evaluar aparte, fuera
  del alcance de esta migración.

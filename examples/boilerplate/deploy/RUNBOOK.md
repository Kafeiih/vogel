# Runbook Operativo — Go Bluprint

Guia de respuesta a incidentes para el equipo de operaciones.

---

## 0. Configuracion del compose de despliegue

Cada ambiente (testing, staging, produccion) es un host propio con su
`deploy/.env`, que nunca se commitea, y Docker Compose 2.20 o posterior. La plantilla es `deploy/env.example`:
copiarla a `deploy/.env` y completarla. Compose usa ese archivo para
interpolar las variables `${...}` del propio compose y lo pasa como
`env_file` a los procesos que sirven (`api`, y `worker` si existe).
Variables obligatorias (si falta alguna, `docker compose` falla antes de
crear contenedores):

| Variable | Uso |
|---|---|
| `APP_VERSION` | Tag de las imagenes `ghcr.io/kafeiih/vogel-boilerplate*` del servicio (nunca `latest`); la API tambien lo informa como su version |
| `APP_ENV` | `production` en produccion (logs en JSON, `SWAGGER_ENABLED` prohibido); otro nombre, p. ej. `staging`, en los demas ambientes |
| `DB_HOST`, `DB_NAME` | Host y base; el compose arma con ellos los DSN de los dos roles (`DB_PORT` y `DB_SSLMODE` son opcionales: `5432` y `verify-full`) |
| `APP_MIGRATOR_PASSWORD` | Rol `app_migrator`, dueño del esquema; solo lo usan `migrate`, `grants` y la creacion de roles. Los procesos que sirven la reciben vacia |
| `APP_RUNTIME_PASSWORD` | Rol `app_runtime`, con el que sirven `api` (y `worker`, si existe) |
| `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID`, `CERBOS_HOST`, ... | Configuracion de la aplicacion; la plantilla lista todas, con las opcionales comentadas y su valor por defecto |

Las contraseñas viajan dentro de URLs `postgres://`: generarlas sin
caracteres especiales, p. ej. `openssl rand -hex 24`. Los procesos que sirven
reciben `POSTGRES_PASSWORD` y `APP_MIGRATOR_PASSWORD` vacias aunque esten
en `.env`, para que el proceso que atiende requests no
tenga credenciales capaces de alterar el esquema.

**Base de datos.** Produccion usa AWS RDS; los demas ambientes pueden usar
RDS o el Postgres empaquetado:

- **RDS** (por defecto): `DB_HOST` es el endpoint de la instancia y los DSN
  usan `sslmode=verify-full` con `/etc/ssl/rds/global-bundle.pem`. La CA
  de RDS no viene en la imagen: descargar el bundle una vez por host, junto
  al compose (o en la ruta de `RDS_CA_BUNDLE`); si falta, `docker compose up`
  falla nombrando la ruta:
  ```bash
  curl -fsSo deploy/rds-global-bundle.pem https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem
  ```
  Los roles se crean **una vez por instancia** con el usuario master de RDS,
  que no se guarda en `.env` (solo vive en el shell de esa ejecucion; empezar
  la linea con un espacio para que la clave no quede en el historial):
  ```bash
   DB_ADMIN_USER=<master> DB_ADMIN_PASSWORD=<clave-master> \
    docker compose -f deploy/docker-compose.yaml --profile tools run --rm db-roles
  ```
  Se conecta a `DB_HOST` y `DB_NAME` de `.env`. Repetirlo es seguro: crea
  el rol que falte y rota las dos contraseñas a las de `.env`.
- **Postgres empaquetado** (testing o staging): descomentar el bloque
  correspondiente de la plantilla, que fija `COMPOSE_PROFILES=bundled-db`
  (asi todo comando de compose incluye el servicio `postgres`),
  `DB_HOST=postgres`, `DB_SSLMODE=disable`, `DB_REQUIRE_TLS=false` y
  `POSTGRES_PASSWORD`. Los roles
  los crea `deploy/initdb/10-roles.sh` en el **primer** arranque del volumen;
  para un volumen existente, ver «Actualizar un volumen existente». Sin TLS:
  solo es aceptable dentro de la red privada del compose, nunca en produccion.
  El bundle de RDS tambien debe existir en estos hosts (el compose lo monta
  siempre); descargarlo igual que arriba.

`migrate`, `grants` y los procesos que sirven corren con el sistema de
archivos raiz de solo lectura (`read_only: true`) y un `tmpfs` chico en
`/tmp`, sin ninguna capability de Linux (`cap_drop: [ALL]`) y con
`no-new-privileges`: los binarios no escriben a disco (los logs van a stdout;
el worker, si existe, solo escribe su archivo de heartbeat en `/tmp`) ni
necesitan privilegios. Postgres conserva solo las capabilities que usa su entrypoint
para ajustar permisos del directorio de datos y bajar al usuario `postgres`
(`CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `SETGID`, `SETUID`), tambien con
`no-new-privileges`. Las imagenes de los compose y las bases del `Dockerfile`
estan fijadas por version exacta y digest; ver «Parches» abajo.

Healthchecks: la imagen de la API consulta `/healthz`.
<!-- vogel:component worker begin -->
La del worker,
que no publica puertos (su `/metrics` escucha en `WORKER_METRICS_LISTEN_ADDR`,
`:9091` por defecto, dentro de la red del compose), corre `./worker healthcheck`, que falla si el worker
no reescribio su archivo de heartbeat (en `/tmp`, cada 10s mientras procesa
trabajos; ver `cmd/worker/heartbeat.go`) en los ultimos 30s. Un worker `unhealthy` esta
colgado o deteniendose; no indica por si solo que la base este caida.
<!-- vogel:component worker end -->

Despues de cada `migrate up`, el servicio de una sola ejecucion `grants`
aplica `deploy/initdb/runtime-grants.sql` como `app_migrator`:
`SELECT`/`INSERT` sobre `audit_log` y `SELECT` sobre las tablas de version de
goose.
<!-- vogel:component worker begin -->
Tambien DML sobre las tablas de River.
<!-- vogel:component worker end -->
Las tablas propias de la aplicacion reciben DML de `app_runtime` por los
privilegios por defecto que deja `10-roles.sh`.

Con el Postgres empaquetado, la base no publica puertos en el host: solo es
accesible desde la red del compose. Para inspeccionarla:
`docker compose -f deploy/docker-compose.yaml exec postgres psql -U postgres boilerplate_db`.
(`docker-compose.developer.yaml` si publica el 5433, solo para desarrollo.)

**TLS:** `DB_REQUIRE_TLS` (por defecto `true`, con cualquier `APP_ENV`)
rechaza `disable`, `allow`, `prefer` y `require`; con RDS se deja sin definir.
Solo el bloque del Postgres empaquetado lo pone en `false`.

**Contrato OpenAPI:** `APP_ENV=development` no lo activa. `/openapi.yaml`
solo se sirve con `SWAGGER_ENABLED=true`, que `deploy/.env` no debe definir; con
`APP_ENV=production` esa combinacion hace fallar el arranque.

<!-- vogel:component authzcerbos begin -->
**Cerbos:** `CERBOS_HOST` y `CERBOS_PLAINTEXT` son obligatorias en
`deploy/.env` y van siempre de a pares: sin cualquiera de las dos,
`docker compose` no arranca. Un PDP en otro host se usa con su host y
`CERBOS_PLAINTEXT=false` (TLS), nunca con `true`. Un modo TLS equivocado hace
fallar el arranque del `api` con un error que nombra el modo. Un PDP sin
politicas reporta sano y niega todo: despues de cada despliegue de politicas,
verifique que el PDP las cargo.
<!-- vogel:component authzcerbos end -->
<!-- vogel:component cerbos begin -->

El servicio `cerbos` corre la imagen del PDP con las politicas de
`cerbos/policies` horneadas (ver `cerbos/README.md`). Sirve gRPC sin TLS, por
eso vive solo en la red `authz`, que es `internal` y no publica puertos: solo
el `api` llega a el. `env.example` trae el par del PDP empaquetado
(`cerbos:3593`, `true`). Para usar un PDP externo, quite del compose el
servicio `cerbos`, la entrada `cerbos` del `depends_on` del `api` y su red
`authz`; si no, el `api` sigue esperando al PDP empaquetado. Las politicas
viven en `/bundle/policies` de la imagen, no en un volumen, asi que cada
version nueva sirve sus propias politicas. Para verificar que las cargo:

```bash
docker compose -f deploy/docker-compose.yaml logs cerbos | grep "executable policies"
# "Found 0 executable policies" = toda verificacion de permisos responde 403
```
<!-- vogel:component cerbos end -->

### Verificar las firmas antes de desplegar

El release firma cada imagen del servicio con cosign (ver "Publicar imágenes
y CI" en el README). Desplegar siempre con:

```bash
deploy/verify-images.sh && docker compose -f deploy/docker-compose.yaml up -d
```

(o `make deploy`). El script baja las imagenes y verifica, por el digest que
acaba de bajar, la firma de cada imagen que no esta fijada por digest (las
del servicio), y que esa firma diga la version del tag (la anotacion
`version` que agrega el release, asi un tag movido a una imagen anterior
tambien se rechaza); si una no tiene firma valida, sale con error y no se
despliega nada. `up -d` no vuelve a bajar una imagen que ya esta local, asi que levanta
justo lo que se verifico. Necesita `cosign` en el host y la clave publica en
`deploy/cosign.pub` (o en la ruta de `COSIGN_PUBLIC_KEY`).

Una firma rechazada es un incidente: la imagen del registry no es la que
publico el release. No desplegar, avisar segun la seccion 12 y comparar el
digest con el del run del release. `IMAGE_VERIFY=off` salta la verificacion
(con un aviso) y solo vale para versiones publicadas antes de que el release
firmara. Igual intenta bajar las imagenes; si el registry no responde, avisa y
despliega las imagenes que ya estan en el host.

Una version firmada antes de rotar la clave se verifica con la clave publica
anterior: `COSIGN_PUBLIC_KEY=deploy/cosign-<año>.pub deploy/verify-images.sh`
(ver "Publicar imágenes y CI" en el README).

### Parches

Nada se actualiza solo: las imagenes y los modulos estan fijados para que
cada build sea reproducible, asi que los parches llegan como PRs que alguien
revisa y despliega.

| Que | Cadencia | Mecanismo |
|---|---|---|
| Imagenes base del `Dockerfile` (`golang`, `alpine`) | Semanal | Dependabot (`docker`, `.github/dependabot.yml`) propone tag y digest nuevos en un PR agrupado |
| Imagenes de los compose (`postgres`, `cerbos`) | Semanal | Dependabot (`docker-compose`) hace lo mismo en `deploy/` y `examples/api/` |
| Modulos Go (vogel y este boilerplate) | Semanal | Dependabot (`gomod`), un PR agrupado por modulo; `govulncheck` en CI |
| Vulnerabilidades conocidas en las imagenes construidas | Cada push o PR y cada lunes (06:17 UTC) | Workflow `Trivy` (`.github/workflows/trivy.yaml`): construye las imagenes del servicio desde este `Dockerfile` y falla con hallazgos HIGH o CRITICAL que tengan version corregida |
| Paquetes del sistema de la imagen (`apk`) | En cada rebuild | El runtime parte de `alpine` fijado por digest: un rebuild sin bump no trae parches, por eso importa mergear el PR semanal de Dependabot |

Objetivo sugerido (ajustarlo a la politica del equipo): mergear y desplegar
el PR semanal de Dependabot dentro de la misma semana (publicar un tag
`vX.Y.Z` nuevo, que el release construye y firma, y desplegarlo con ese
`APP_VERSION`; una imagen construida en el host no lleva firma y
`deploy/verify-images.sh` la rechaza), y corregir un hallazgo CRITICAL de Trivy
en produccion en 48 horas.

**Si el workflow `Trivy` falla:**

1. Abrir el log del paso que fallo: `Scan config` (configuracion del
   `Dockerfile`) o `Scan images` (paquete del sistema o modulo Go con CVE).
   La tabla indica paquete, version instalada y version corregida.
2. Si es un modulo Go: subirlo a la version corregida en el `go.mod` que
   corresponda (`go get <modulo>@<version> && go mod tidy`), en su propio PR.
   Si el modulo llega por `vogel`, actualizar tambien el `go.mod` de la raiz.
3. Si es un paquete de la imagen base: esperar o adelantar el bump de
   Dependabot (`docker buildx imagetools inspect <imagen:tag>` da el digest
   nuevo) y reconstruir.
4. Si no hay version corregida, el workflow ya lo ignora
   (`--ignore-unfixed`). Si se decide aceptar un hallazgo con correccion
   disponible, registrarlo en `.trivyignore` en la raiz con el CVE, el
   motivo y una fecha de revision; nunca desactivar el paso.
5. Una falla en el cron del lunes sin cambios en el repositorio es una
   advisory nueva contra lo que ya esta desplegado: tratarla como incidente
   segun su severidad (seccion 12), no solo como CI en rojo.

### Actualizar un volumen existente

Aplica a un volumen `pgdata` creado con el compose anterior, en el que
`migrate` y los procesos que sirven usaban el superusuario `postgres`. En ese volumen
los roles `app_migrator` y `app_runtime` no existen (`10-roles.sh` corre solo
sobre un volumen vacio) y todas las tablas son de `postgres`, asi que
`migrate` como `app_migrator` fallaria. **No hace falta borrar el volumen**:

1. Respaldar la base (ver seccion 9):
   ```bash
   docker compose -f deploy/docker-compose.yaml exec -T postgres \
     pg_dump -U postgres -Fc boilerplate_db > respaldo-pre-roles.dump
   ```
2. Detener lo que escribe (el paso 3 vuelve a levantar solo Postgres):
   `docker compose -f deploy/docker-compose.yaml stop`.
3. Actualizar el compose y completar `deploy/.env` con las variables de
   arriba. Levantar solo Postgres, que ahora recibe las contraseñas de los
   roles: `docker compose -f deploy/docker-compose.yaml up -d postgres`.
4. Crear los roles corriendo el mismo script de inicializacion como
   superusuario:
   ```bash
   docker compose -f deploy/docker-compose.yaml exec postgres \
     sh /docker-entrypoint-initdb.d/10-roles.sh
   ```
5. Transferir a `app_migrator` los objetos que crearon las migraciones
   anteriores y dar a `app_runtime` DML sobre las tablas que ya existian:
   ```bash
   docker compose -f deploy/docker-compose.yaml exec -T postgres \
     psql -v ON_ERROR_STOP=1 -U postgres -d boilerplate_db \
     < deploy/initdb/upgrade-ownership.sql
   ```
<!-- vogel:component worker begin -->
   Si se cambio `WORKER_SCHEMA`, agregue `-v worker_schema=<esquema>` al
   `psql` (por defecto el script usa `river`).
<!-- vogel:component worker end -->
6. Desplegar normalmente: `deploy/verify-images.sh && docker compose -f deploy/docker-compose.yaml up -d`.
   `migrate` corre como `app_migrator`, `grants` aplica
   `runtime-grants.sql` y los procesos que sirven arrancan como `app_runtime`.
7. Cambiar la contraseña del superusuario, que en el compose anterior era
   `postgres` y que `POSTGRES_PASSWORD` no cambia en un volumen existente:
   ```bash
   docker compose -f deploy/docker-compose.yaml exec postgres \
     psql -U postgres -c "\password postgres"
   ```

Verificar que `app_runtime` quedo con los privilegios esperados:

```sql
SELECT t,
       has_table_privilege('app_runtime', t, 'INSERT') AS insert,
       has_table_privilege('app_runtime', t, 'UPDATE') AS update
FROM unnest(ARRAY['audit_log'
-- vogel:component worker begin
  , 'river.river_job'
-- vogel:component worker end
]) AS t;
-- audit_log: insert t, update f.
-- vogel:component worker begin
-- river.river_job: insert t, update t.
-- vogel:component worker end
```

**Por que no `REASSIGN OWNED BY postgres TO app_migrator`:** `postgres` es el
superusuario de arranque y es dueño del catalogo del sistema, asi que
PostgreSQL rechaza el comando ("required by the database system"). Aun con
otro dueño anterior, `REASSIGN OWNED` mueve todo lo que ese rol posee en la
base (la base misma, el esquema `public`, las extensiones), no solo las
tablas de la aplicacion. `upgrade-ownership.sql` nombra exactamente lo que
mueve: tablas, vistas, secuencias, funciones y tipos de `public` (y, con el
worker, del esquema de River y el esquema mismo) que no pertenecen a una
extension.
Las funciones de `pgcrypto` y la extension siguen siendo de `postgres`; el
esquema `public` conserva su dueño. Correr el script dos veces no cambia
nada.

Si algo falla a mitad de camino: `upgrade-ownership.sql` corre en una sola
transaccion (o se aplica entero o no se aplica), y los dos scripts se pueden
repetir. Como ultimo recurso, restaurar el respaldo del paso 1 con
`pg_restore --clean`.

---

## 1. Base de datos no responde

**Sintoma:** `/healthz` devuelve 503 con `"status": "degraded"`, `/readyz` devuelve 503.

**Verificar:**

```bash
# Desde el servidor de la app
curl -s http://localhost:8080/healthz | jq .

# Conectividad directa a PostgreSQL
pg_isready -h <DB_HOST> -p 5432 -U <DB_USER>

# Postgres empaquetado: estado del container
docker ps | grep postgres
docker logs postgres --tail 50
```

**Si RDS esta caido o no acepta conexiones:**

1. Revisar el estado de la instancia y sus eventos en la consola de RDS
   (reinicio, failover, mantenimiento, almacenamiento lleno)
2. Verificar que el security group de RDS permite el 5432 desde este host
3. Verificar el bundle de la CA: `deploy/rds-global-bundle.pem` (o
   `RDS_CA_BUNDLE`) existe; sin el, `verify-full` rechaza el certificado

**Si el Postgres empaquetado esta caido:**

1. Reiniciar el container: `docker compose -f deploy/docker-compose.yaml restart postgres`
2. Esperar al healthcheck (5s interval, 3 retries)
3. Verificar que `/healthz` vuelve a 200
4. Revisar logs de PostgreSQL para la causa: `docker logs postgres --since 30m`

**Si PostgreSQL responde pero la app no conecta:**

1. Verificar que `DB_URL` es correcto en las variables de entorno
2. Verificar que el firewall/security group permite el puerto 5432
3. Verificar SSL: en staging/produccion `sslmode=verify-full` (o
   `verify-ca`) es obligatorio. `RequireTLS` rechaza `sslmode=require` porque
   cifra sin verificar el certificado del servidor; si el arranque falla con
   ese error, ajustar el DSN y, si hace falta, `sslrootcert`
4. Revisar logs de la app: `docker logs api --tail 100 | grep "database"`

**Prevencion:** Configurar alerta en Prometheus cuando `db_pool_connections_acquired == db_pool_connections_max` por mas de 1 minuto.

---

## 2. Pool de conexiones agotado

**Sintoma:** Requests lentos o con timeout. Metrica `db_pool_acquire_canceled_total` subiendo.

**Verificar:**

```bash
# Metricas del pool
curl -s http://localhost:8080/metrics | grep db_pool

# Buscar valores criticos:
# db_pool_connections_acquired == db_pool_connections_max  → pool lleno
# db_pool_acquire_empty_total subiendo rapido             → no hay conexiones disponibles
# db_pool_acquire_duration_seconds subiendo               → espera larga para obtener conexion
```

**Si hay queries lentas bloqueando conexiones:**

1. Identificar queries lentas en PostgreSQL:
   ```sql
   SELECT pid, now() - pg_stat_activity.query_start AS duration, query
   FROM pg_stat_activity
   WHERE state != 'idle'
   ORDER BY duration DESC
   LIMIT 10;
   ```
2. Matar queries que lleven mas de 30s:
   ```sql
   SELECT pg_terminate_backend(pid)
   FROM pg_stat_activity
   WHERE duration > interval '30 seconds'
   AND state != 'idle';
   ```
3. Revisar slow query logs de la app: `docker logs api | grep "slow query"`

**Si hay pico de trafico:**

1. Verificar `http_requests_total` por rate inusual
2. Verificar si el rate limiting esta actuando: buscar respuestas con status 429
3. Si es trafico legitimo, escalar replicas y ajustar `DB_MAX_CONNS`

**Ajustar pool:**

El presupuesto de conexiones activas se calcula por el hardware del servidor de base de datos, no por usuarios ni requests concurrentes: punto de partida `(nucleos x 2) + discos` del servidor PostgreSQL, **en total**. Ese presupuesto se reparte entre todas las replicas: la suma de sus `DB_MAX_CONNS` debe quedar cerca de el. Mas conexiones no dan mas throughput; un pool siempre lleno con queries lentas se arregla en las queries (ver seccion 3), no subiendo el pool.

| Variable | Default | Cuando cambiar |
|----------|---------|-------------|
| `DB_MAX_CONNS` | 25 | Repartir el presupuesto entre replicas (ver abajo); subirlo solo si el servidor tiene CPU libre y el pool esta lleno con queries rapidas |
| `DB_MIN_CONNS` | 5 | Muchos `acquire_empty` (creando conexiones nuevas frecuentemente) |

El total entre todas las replicas no debe exceder `max_connections` de PostgreSQL (default: 100), con margen para administracion y migraciones:

```
replicas_api x DB_MAX_CONNS + replicas_worker x DB_MAX_CONNS + reserva < max_connections
```

Ejemplo: servidor de 4 nucleos y 1 disco -> presupuesto de ~9 conexiones activas en total. Con 3 replicas del API y 1 worker: `DB_MAX_CONNS` en 2 para cada API y en 3 para el worker suman 9, con `DB_MIN_CONNS` en 1 (nunca mayor que `DB_MAX_CONNS`: el arranque lo valida y falla). Si un pool de 2 por replica no alcanza para su concurrencia, poner PgBouncer delante del API en vez de subir los pools o `max_connections`. El worker no pasa por PgBouncer en modo transaccion (River necesita `LISTEN`), asi que el presupuesto se reparte entre los dos: por ejemplo, `default_pool_size` de PgBouncer en 6 para todo el API mas los 3 del worker suman 9 conexiones con el servidor. Ver `docs/WIRING.md` seccion 7 (que cambia en modo transaccion: timeouts con `ALTER ROLE` e iguales en `postgres.Config`, `default_query_exec_mode=exec` y el worker con conexion de sesion).

---

## 3. Slow queries en produccion

**Sintoma:** Logs con `"msg":"slow query detected"` y duracion > 200ms.

**Verificar:**

```bash
# Buscar slow queries en logs recientes
docker logs api --since 1h | grep "slow query"

# Ver las queries mas lentas en PostgreSQL
```

```sql
-- Top 10 queries por tiempo promedio (requiere pg_stat_statements)
SELECT query, calls, mean_exec_time, total_exec_time
FROM pg_stat_statements
ORDER BY mean_exec_time DESC
LIMIT 10;

-- Verificar indices faltantes
SELECT relname, seq_scan, idx_scan
FROM pg_stat_user_tables
WHERE seq_scan > idx_scan
ORDER BY seq_scan DESC;
```

**Acciones:**

1. Si es una query sin indice → crear indice y monitorear
2. Si es una tabla grande con seq scan → analizar el query plan con `EXPLAIN ANALYZE`
3. Si es un bloqueo → verificar locks:
   ```sql
   SELECT * FROM pg_locks WHERE NOT granted;
   ```

**Prevencion:** Configurar alerta cuando el P99 de latencia supere 2s (ver "Latencia alta" en [Alertas recomendadas](#alertas-recomendadas-prometheus)).

---

## 4. Rate limiting activado (429)

**Sintoma:** Usuarios reportan errores. Metrica `http_requests_total{status="429"}` subiendo.

**Verificar:**

```bash
# Ver cuantos 429 hay por endpoint
curl -s http://localhost:8080/metrics | grep 'http_requests_total.*429'
```

**Si es un ataque/abuso:**

1. Identificar la IP en los logs: `docker logs api | grep "429"`
2. Si es una sola IP, bloquear en nginx:
   ```nginx
   deny 1.2.3.4;
   ```
3. Considerar bajar el limite temporal: cambiar de 100 req/min a 50 req/min

**Si es trafico legitimo:**

1. Verificar que el cliente envia requests eficientemente (no polling excesivo)
2. Si el limite es bajo para el caso de uso, ajustar en `router.go`:
   - IP: `httprate.LimitByIP(100, 1*time.Minute)` → subir el 100
   - Usuario autenticado: `httprate.Limit(1000, ...)` → subir el 1000
3. Redesplegar con el nuevo limite

**Limites actuales:**

| Scope | Limite | Donde |
|-------|--------|-------|
| Por IP (global) | 100 req/min | Todas las rutas |
| Por usuario autenticado | 1000 req/min | Rutas autenticadas |
| Auditoria por usuario | 30 req/min | `/audit/*` |

---

## 5. Deployment fallido

**Sintoma:** La nueva version no arranca o arranca con errores.

**Rollback inmediato:**

```bash
# Volver a la version anterior
# Cambiar APP_VERSION en deploy/.env al tag anterior; el script baja esa
# version y verifica su firma antes de bajar el servicio
deploy/verify-images.sh
docker compose -f deploy/docker-compose.yaml down
docker compose -f deploy/docker-compose.yaml up -d
```

Si la version anterior se publico antes de que el release firmara, el script
la rechaza: correrlo con `IMAGE_VERIFY=off deploy/verify-images.sh`, que la
baja igual sin verificarla.

**Si el problema es una migracion:**

Las migraciones no corren al arrancar los procesos que sirven (`./api server`
solo sirve): las aplica el servicio `migrate` del compose (`./api migrate up`)
antes de que arranquen. Si `migrate` falla, no arranca ninguno; revisar
`docker compose -f deploy/docker-compose.yaml logs migrate`.
<!-- vogel:component worker begin -->
`./worker server` solo procesa jobs. `./api migrate up` incluye el esquema y
las migraciones de River, y `./api migrate down` nunca revierte River: sus
migraciones de bajada borran los jobs encolados.
<!-- vogel:component worker end -->

1. **No** desplegar la version nueva hasta resolver la migracion
2. Revertir la ultima migracion con el subcomando del propio binario, usando
   la URL del rol migrador (el dueño de las tablas):
   ```bash
   # Con el compose de despliegue:
   docker compose -f deploy/docker-compose.yaml run --rm migrate migrate down
   # O con el binario directamente:
   DB_URL="<url del rol migrador>" ./api migrate down
   ```
   `migrate down` revierte solo la ultima migracion de este servicio, toma el
   mismo advisory lock que `migrate up` y nunca toca `audit_log` (ni River). No
   uses el CLI de `goose` directo: se salta ese lock y no sabe de las tablas
   de version separadas de cada conjunto. `./api migrate status` muestra el
   estado antes y despues.
   `cmd/api/migrate_integration_test.go` prueba que se revierte solo la
   ultima migracion de este servicio (y que su SQL de bajada corre) y que
   `audit_log` (y River) quedan intactos. El advisory lock no lo prueba ese
   test: lo cubren los tests de integracion de `vogel/migrate`.
3. Verificar que la version anterior funciona con el schema revertido
4. Investigar la causa del fallo en la migracion

**Si el problema es la app (no migracion):**

1. Revisar logs de inicio: `docker logs api --tail 50`
2. Errores comunes:
   - `environment variable X is required` → falta variable de entorno
   - `connecting to database` → DB_URL incorrecto o DB inaccesible
   - `initializing zitadel` → ZITADEL_ISSUER o CLIENT_ID incorrectos, o Zitadel no responde
3. Corregir y redesplegar, o hacer rollback a la version anterior

---

## 6. App no arranca

**Sintoma:** El container se reinicia repetidamente o se queda en estado "unhealthy".

**Verificar:**

```bash
# Estado del container
docker ps -a | grep api

# Logs de inicio
docker logs api --tail 100

# Si el container muere inmediatamente
docker logs api 2>&1 | head -20
```

**Errores comunes al inicio:**

| Error en log | Causa | Solucion |
|-------------|-------|----------|
| `config errors: environment variable DB_URL is required` | Falta variable | Verificar `.env` o variables de entorno |
| `connecting to database: pinging database` | DB no accesible | Verificar DB_URL, firewall, SSL |
| `initializing zitadel: context deadline exceeded` | Zitadel no responde en 15s | Verificar ZITADEL_ISSUER accesible |
| `address already in use` | Puerto ocupado | Otro proceso usa el puerto 8080 |

---

<!-- vogel:component zitadel begin -->
## 7. Certificado TLS / Zitadel JWKS

**Sintoma:** Todas las requests autenticadas fallan con 401.

**Verificar:**

```bash
# Probar endpoint publico (no requiere auth)
curl -s http://localhost:8080/healthz

# Si healthz funciona pero auth falla, verificar Zitadel.
# <host> es el host de ZITADEL_ISSUER (sin https://). Escribir siempre el
# esquema: sin el, curl probaria http en el puerto 80.
curl -s https://<host>/.well-known/openid-configuration
```

**Si Zitadel no responde:**

1. Verificar que `ZITADEL_ISSUER` es accesible desde el servidor de la app
2. Verificar DNS y firewall
3. Si Zitadel esta temporalmente caido, la app sigue rechazando requests hasta que pueda refrescar las JWKS keys
4. Reiniciar la app cuando Zitadel este disponible: `docker restart api`

**Si el certificado TLS de Zitadel expiro:**

1. Renovar el certificado en el servidor de Zitadel
2. Reiniciar la app para refrescar la cache de JWKS
<!-- vogel:component zitadel end -->
<!-- vogel:slot runbook-section7 -->

---

## 8. Disco lleno (logs)

**Sintoma:** La app deja de escribir logs o PostgreSQL se detiene por falta de espacio.

**Verificar:**

```bash
df -h
docker system df
```

**Accion inmediata:**

```bash
# Limpiar logs de Docker antiguos
docker system prune -f

# Si los logs de un container son muy grandes
truncate -s 0 $(docker inspect --format='{{.LogPath}}' api)
```

**Prevencion:** Configurar log rotation en Docker daemon:

```json
// /etc/docker/daemon.json
{
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "50m",
    "max-file": "3"
  }
}
```

---

## 9. Respaldos y prueba de restauracion

**Objetivo:** poder reconstruir la base (datos, `audit_log`, jobs) en otro
servidor y saber cuanto tarda. Un respaldo que nunca se restauro no cuenta.

| Elemento | Minimo |
|---|---|
| Que | RDS: backups automaticos con PITR (retencion de al menos 7 dias) y un snapshot manual antes de cada despliegue con migraciones. Postgres empaquetado: `pg_dump -Fc` diario de `boilerplate_db` |
| Cifrado | En reposo, con una clave guardada fuera del servidor de la base (p. ej. `age` o `gpg` con clave publica, o el KMS del proveedor), y en transito |
| Donde | Fuera del host y de la cuenta de la base (otro bucket o region), con escritura solo para el proceso de respaldo |
| Retencion | 7 diarios, 4 semanales, 12 mensuales (ajustar a la politica de datos personales) |
| Quien | Infraestructura |

**Simulacro con RDS:** restaurar el snapshot (o un punto en el tiempo) a una
instancia nueva, apuntar una copia de `deploy/.env` a ella y seguir desde el
paso 5 de abajo.

**Respaldo del Postgres empaquetado (ejemplo con `age`):**

```bash
docker compose -f deploy/docker-compose.yaml exec -T postgres \
  pg_dump -U postgres -Fc boilerplate_db \
  | age -r "$BACKUP_AGE_PUBLIC_KEY" > "boilerplate_db-$(date +%F).dump.age"
# subir el archivo al almacenamiento de respaldos y verificar su tamaño
```

**Simulacro de restauracion (al menos trimestral):**

1. Bajar el respaldo mas reciente y descifrarlo en una maquina de pruebas:
   `age -d -i clave.txt respaldo.dump.age > respaldo.dump`.
2. Levantar un Postgres vacio de la misma version mayor, con la base y los
   roles creados por `deploy/initdb/10-roles.sh`.
3. Restaurar como el rol dueño:
   `pg_restore -U postgres -d boilerplate_db --no-owner --role=app_migrator respaldo.dump`.
4. Aplicar `deploy/initdb/runtime-grants.sql` como `app_migrator`.
5. Verificar: `SELECT count(*), max(created_at) FROM audit_log;` coincide con
   lo esperado; la API arranca contra esa base y `/healthz` responde 200.
6. Registrar el resultado abajo y borrar la copia descifrada.

| Campo | Valor (lo completa el operador) |
|---|---|
| Ultima prueba de restauracion | `AAAA-MM-DD` |
| Respaldo usado (fecha) | |
| Tiempo total de restauracion | |
| Resultado y observaciones | |
| Responsable | |

---

## 10. Rotacion de secretos

Todos los secretos salen del entorno (`deploy/.env` o el gestor de secretos
de la plataforma): rotarlos no requiere cambios de codigo, solo cambiar el
valor y reiniciar el proceso que lo usa. Rotar ante cualquier sospecha de
exposicion y, como minimo, una vez al año.

| Secreto | Como rotarlo | Como verificar |
|---|---|---|
| `APP_RUNTIME_PASSWORD` | `ALTER ROLE` en la base en marcha (RDS o empaquetada), sin recrear nada: ver «Rotar las contraseñas de los roles» abajo | `/healthz` responde 200, el worker (si existe) queda `healthy` y el log no muestra `password authentication failed` |
| `APP_MIGRATOR_PASSWORD` | Igual que la anterior; el valor nuevo lo usan `migrate` y `grants` en el proximo despliegue | `docker compose -f deploy/docker-compose.yaml run --rm migrate migrate status` |
| Usuario master de RDS | Rotarlo en la consola de RDS (o Secrets Manager); no vive en `deploy/.env` | `db-roles` con la clave nueva |
| `POSTGRES_PASSWORD` (superusuario del Postgres empaquetado) | `docker compose -f deploy/docker-compose.yaml exec postgres psql -U postgres -c "\password postgres"` y actualizar `deploy/.env` | `psql` con la contraseña nueva |
<!-- vogel:component zitadel begin -->
| Zitadel (clave o secreto de la aplicacion API, si se usa introspeccion) | Crear una clave nueva en la consola de Zitadel (aplicacion API → Keys), desplegarla, reiniciar `api` (y `worker`, si existe) y recien entonces borrar la vieja. `ZITADEL_CLIENT_ID` no es secreto | Las requests autenticadas responden 200; el log no muestra `initializing zitadel` |
<!-- vogel:component zitadel end -->
<!-- vogel:component authzcerbos begin -->
| Cerbos (certificado TLS del PDP) | Renovar el certificado en el PDP; si es de una CA propia, desplegar primero la CA nueva en los clientes | Las rutas con `RequirePermission` responden 200 o 403, no 503 |
<!-- vogel:component authzcerbos end -->

<!-- vogel:component storage begin -->

| Secreto | Como rotarlo | Como verificar |
|---|---|---|
| Almacenamiento (`STORAGE_<NOMBRE>_ACCESS_KEY` y `_SECRET_KEY`) | Crear un segundo par de claves en el proveedor, desplegarlo, reiniciar, desactivar el par viejo y luego borrarlo | Una subida y una descarga de prueba; los enlaces firmados con el par viejo dejan de funcionar al desactivarlo |

<!-- vogel:component storage end -->
<!-- vogel:component notification begin -->

| Secreto | Como rotarlo | Como verificar |
|---|---|---|
| `SENDGRID_API_KEY` o `SMTP_PASSWORD` | Crear la clave nueva en el proveedor con el minimo permiso (solo envio), desplegarla, reiniciar `worker` y revocar la vieja | Un correo de prueba llega; el proveedor muestra la clave vieja sin uso |

<!-- vogel:component notification end -->

Despues de rotar por una exposicion, revisar `audit_log` y los logs del
proveedor afectado desde la fecha probable de la fuga.

### Rotar las contraseñas de los roles sin recrear Postgres

`deploy/initdb/10-roles.sh` (y el `POSTGRES_PASSWORD` de la imagen) solo
corren cuando el volumen `pgdata` esta **vacio**: en un volumen existente,
cambiar `APP_RUNTIME_PASSWORD` o `APP_MIGRATOR_PASSWORD` en `deploy/.env` no
cambia nada en la base. La contraseña vive en el catalogo de PostgreSQL y se
cambia con `ALTER ROLE` sobre la instancia en marcha; no hace falta recrear
el contenedor ni, mucho menos, el volumen.

1. Generar el valor nuevo (`openssl rand -hex 24`: viaja dentro de una URL
   `postgres://`, sin caracteres especiales).
2. Cambiarlo en la base. `\password` lo pide por teclado y envia solo el
   hash SCRAM, asi que el valor no queda en el historial del shell, en la
   lista de procesos ni en el log de Postgres:
   ```bash
   docker compose -f deploy/docker-compose.yaml exec postgres \
     psql -U postgres -d boilerplate_db -c "\password app_runtime"
   ```
   (`app_migrator` para `APP_MIGRATOR_PASSWORD`.) Las conexiones ya abiertas
   siguen funcionando; las nuevas exigen el valor nuevo.
   Con RDS, en vez de los pasos 2 y 3: actualizar `deploy/.env` y correr
   `db-roles` (seccion 0), que fija las dos contraseñas a las de `.env`.
3. Actualizar `APP_RUNTIME_PASSWORD` en `deploy/.env` (o en el gestor de
   secretos).
4. Recrear solo los procesos que usan ese rol, **sin** tocar Postgres:
   ```bash
   docker compose -f deploy/docker-compose.yaml up -d --no-deps api
   # vogel:component worker begin
   docker compose -f deploy/docker-compose.yaml up -d --no-deps worker
   # vogel:component worker end
   ```
   `--no-deps` importa: el servicio `postgres` tambien recibe esas variables
   (para `10-roles.sh`), asi que un `up -d` sin nombrar servicios lo
   recrearia por cambio de configuracion. Para `app_migrator` no hay que
   reiniciar nada: `migrate` y `grants` toman el valor en el proximo
   despliegue.
5. Verificar (tabla de arriba). Entre los pasos 2 y 4, una conexion nueva del
   pool viejo falla con `password authentication failed`; hacer los pasos
   seguidos, o en una ventana de bajo trafico.

El contenedor de Postgres sigue con el valor viejo en su entorno hasta que se
recree, lo que es inofensivo porque nadie lo lee en un volumen existente.
Excepcion: no correr `10-roles.sh` a mano con ese contenedor sin recrearlo
antes (`up -d postgres`), porque fijaria otra vez las contraseñas viejas.

---

## 11. Revocacion de tokens y sesiones

<!-- vogel:component zitadel begin -->
El boilerplate valida los tokens **localmente** (JWT firmado, el modo por
defecto de `vogel/auth/zitadel`): no consulta a Zitadel en cada request, asi
que **un token ya emitido sigue siendo aceptado hasta su `exp`** aunque la
sesion se cierre en Zitadel.

| Modo | Que pasa al revocar | Ventana |
|---|---|---|
| JWT local (el del boilerplate) | La API no se entera | Hasta el `exp` del token (la vida del access token configurada en Zitadel) |
| Introspeccion (`zitadel.Config.Introspection`, opt-in) | La API consulta a Zitadel y rechaza el token revocado | Hasta `CacheTTL` (30 s por defecto), nunca mas alla del `exp` |

**Revocar a un usuario (cuenta comprometida o baja):**

1. En la consola de Zitadel: usuario → **Desactivar** (o **Bloquear**) y
   cerrar sus sesiones; si es una cuenta de servicio, borrar sus claves.
2. Si sus permisos en Cerbos deben desaparecer ya, quitar sus roles o
   atributos en el origen del principal.
3. Esperar la ventana de la tabla de arriba. En un incidente grave con JWT
   local, rotar las claves de firma de la instancia de Zitadel invalida
   **todos** los tokens: todos los usuarios vuelven a iniciar sesion.
4. Revisar en `audit_log` lo que hizo ese actor:
   `SELECT * FROM audit_log WHERE actor_id = '<id>' ORDER BY created_at DESC;`.

**Acotar la ventana:** bajar la vida del access token en Zitadel (p. ej. 5 a
15 minutos, con refresh token), o activar la introspeccion agregando
`Introspection` (con `KeyFile` o `ClientSecret` de la aplicacion API) al
`zitadel.Config` que arma `internal/infrastructure/config`. Con
introspeccion hace falta rate limiting delante: cada token desconocido
cuesta una llamada a Zitadel.
<!-- vogel:component zitadel end -->
<!-- vogel:slot runbook-section11 -->

---

## 12. Comunicacion de incidentes

**Quien:** quien detecta abre el incidente y avisa al responsable de guardia.
Seguridad decide si hay datos personales afectados; esa decision dispara las
notificaciones a la autoridad y a los afectados que exija la normativa
aplicable, dentro de sus plazos.

**Cuando:** aviso interno inmediato; actualizaciones cada hora mientras el
incidente este activo (cada 30 minutos si hay impacto a usuarios); informe de
cierre dentro de 5 dias habiles.

**Plantilla:**

```text
[INCIDENTE <id>] <titulo corto> - <ABIERTO | MITIGADO | CERRADO>
Severidad:     <critica | alta | media | baja>
Inicio:        <fecha y hora, zona horaria>   Deteccion: <fecha y hora>
Impacto:       <que no funciona / que datos y cuantos usuarios>
Datos personales afectados: <si | no | en evaluacion>
Que sabemos:   <hechos verificados>
Que hacemos:   <acciones en curso y responsable>
Proxima actualizacion: <hora>
Contacto:      <canal y responsable>
```

**Cierre:** linea de tiempo, causa raiz, acciones correctivas con
responsable y fecha y, si corresponde, la entrada en `CHANGELOG.md` o el
advisory de seguridad (ver `SECURITY.md` en la raiz de `vogel`).

---

<!-- vogel:component worker begin -->
## 13. Worker: jobs que fallan o tardan

**Sintoma:** alertas `WorkerDown`, `WorkerJobErrorRatioHigh` o `WorkerJobSlowP95`.

El worker sirve sus metricas en `/metrics` sobre `WORKER_METRICS_LISTEN_ADDR`
(`:9091` por defecto), aparte del API: `river_job_duration_seconds{kind,outcome}`
(`outcome`: `success`, `error`, `cancel`, `snooze`, `panic`) y las del pool
(`db_pool_*`). Scrapealo con `job="worker"`.

**Verificar:**

```bash
# Desde la red del compose (el puerto no se publica)
docker compose exec worker wget -qO- http://localhost:9091/metrics | grep river_job_duration_seconds_count
docker logs worker --since 30m | grep -i error
```

- `WorkerDown`: el target no responde. Revisar si el contenedor esta
  `unhealthy` (heartbeat) o reiniciando; ver la seccion 6 si no arranca.
- `WorkerJobErrorRatioHigh`: mas del 10% de los intentos de un `kind` termina
  en `error` o `panic`. River reintenta, asi que un ratio sostenido es un job
  que sigue fallando: el log del worker tiene el error de cada intento.
- `WorkerJobSlowP95`: el p95 de un `kind` supera 60s. Revisar dependencias
  externas del job (SMTP, S3) y slow queries (seccion 3). El umbral es un
  punto de partida: ajustalo a la duracion esperada de cada job.
<!-- vogel:component bpms begin -->

**Efectos BPMS sin handler.** Un job `vogel_action` cuyo efecto el worker no
tiene registrado falla con `effect not known to the effect sink` y River lo
reintenta con backoff hasta agotar sus intentos (25 por defecto, a lo largo de
dias). En un despliegue escalonado es esperable y se resuelve solo cuando el
worker nuevo toma el job. Si el efecto se borro o se renombro a proposito,
esos jobs nunca van a correr: listarlos y cancelarlos con un rol que tenga DML
sobre River, reemplazando `river` por su `WORKER_SCHEMA` si lo cambio:

```sql
SELECT id, args->>'effect' AS effect, args->>'case_id' AS case_id, attempt, state
FROM river.river_job
WHERE kind = 'vogel_action' AND args->>'effect' = '<efecto>'
  AND state IN ('available', 'retryable', 'scheduled');

UPDATE river.river_job SET state = 'cancelled', finalized_at = now()
WHERE kind = 'vogel_action' AND args->>'effect' = '<efecto>'
  AND state IN ('available', 'retryable', 'scheduled');
```

Un job en `running` no se toca: termina su intento y queda `retryable`, y se
cancela en la siguiente pasada.
<!-- vogel:component bpms end -->

---

<!-- vogel:component worker end -->
## Alertas recomendadas (Prometheus)

Estas alertas, mas un SLO de disponibilidad (99.5% sin 5xx en 30 dias) con alertas de burn-rate en varias ventanas, estan listas para cargar en `deploy/prometheus/alerts.yml` (con `rule_files:` en `prometheus.yml`). Asumen `job="api"` (y `job="worker"` para el worker) en el scrape: ajusta los selectores si tu configuracion usa otro nombre. CI las valida con `promtool check rules` y corre sus tests (`alerts_test.yml`) con `promtool test rules`.

| Alerta | Condicion | Severidad |
|--------|-----------|-----------|
| DB caida | `/healthz` retorna 503 por > 30s | CRITICA |
| Pool agotado | `db_pool_connections_acquired == db_pool_connections_max` por > 1min | CRITICA |
| Latencia alta | `histogram_quantile(0.99, sum by (le, path) (rate(http_request_duration_seconds_bucket[5m]))) > 2` por > 5min | WARNING |
| Error rate alto | `sum(rate(http_requests_total{status=~"5.."}[5m])) / sum(rate(http_requests_total[5m])) > 0.05` | WARNING |
| Slow queries frecuentes | Mas de 10 logs "slow query" en 5 minutos | WARNING |
| Rate limiting excesivo | `rate(http_requests_total{status="429"}[5m])` > 50/min | WARNING |
| Goroutines creciendo | `go_goroutines` > 1000 por > 10min | WARNING |
| Pool acquire lento | `histogram_quantile(0.99, sum by (le) (rate(db_pool_acquire_wait_seconds_bucket[5m]))) > 1` (p99 de la espera; con `DB_ACQUIRE_TIMEOUT=3s`, cerca de 1s ya es saturacion) | WARNING |
| Conexion retenida | `sum(rate(db_pool_conn_hold_seconds_count[5m])) - sum(rate(db_pool_conn_hold_seconds_bucket{le=~"10|10.0"}[5m])) > 0` (conexiones devueltas despues de mas de `DB_LEAK_THRESHOLD`; el log WARN nombra el codigo que la pidio. Si cambias `DB_LEAK_THRESHOLD`, cambia tambien `le`: debe ser un limite de bucket del histograma, 0.001 a 30 segundos. El regex acepta `10` y `10.0` porque Prometheus 3.x normaliza `le` a decimal) | WARNING |

<!-- vogel:component worker begin -->
Del worker (`job="worker"`, ver seccion 13):

| Alerta | Condicion | Severidad |
|--------|-----------|-----------|
| Worker caido | `up{job="worker"} == 0` por > 1min | CRITICA |
| Jobs fallando | mas del 10% de intentos en `error`/`panic` por `kind`, por > 10min | WARNING |
| Jobs lentos | p95 de `river_job_duration_seconds` por `kind` > 60s por > 10min | WARNING |

<!-- vogel:component worker end -->
`http_request_duration_seconds` es un histograma: no tiene etiqueta `quantile`, los percentiles se calculan con `histogram_quantile` sobre la serie `_bucket`. `db_pool_acquire_duration_seconds` es un acumulado de segundos (sólo da un promedio); para percentiles de la espera por conexión está el histograma `db_pool_acquire_wait_seconds`.

---

## Contactos

| Rol | Responsabilidad |
|-----|----------------|
| Desarrollo | Bugs en la app, migraciones, queries |
| Infraestructura | Docker, nginx, PostgreSQL, red |
| Seguridad | Incidentes de auth, rate limiting, abuso |

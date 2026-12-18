# Política de autorización

La API decide los permisos en el propio proceso, con `vogel/authz/local`: no hay
ningún servicio de políticas aparte. La política es el archivo
[`cmd/api/authz-policy.yaml`](../cmd/api/authz-policy.yaml), que se compila dentro
del binario. Cambiarla requiere un build nuevo, así que pasa por revisión de
código como cualquier otro cambio.

## Formato

```yaml
version: 1
roles:
  admin:
    "audit:entry": [list, view]
  auditor:
    "audit:entry": [view]
```

- `version` debe ser `1`.
- Cada rol lista los tipos de recurso (`resourceKind` de `RequirePermission`) que
  puede usar y, para cada uno, las acciones permitidas.
- Los nombres son exactos y distinguen mayúsculas. No hay comodines ni condiciones.
- Se **deniega por defecto**: una acción se permite solo si algún rol del usuario la
  lista para ese recurso. Un usuario sin roles, un rol, recurso o acción desconocidos
  y una acción vacía son una denegación (403), nunca un error 503.
- El archivo se valida al arrancar: claves desconocidas, roles vacíos, recursos sin
  acciones y entradas duplicadas hacen fallar el arranque.

Los roles los entrega el adaptador de autenticación a partir del token (`Principal.Roles`). El id del usuario y
los atributos del recurso no intervienen: la decisión depende solo de los roles. Las
reglas por instancia (por ejemplo, quién es dueño de un caso) se resuelven en el
servicio.

## Roles y permisos de este boilerplate

| Recurso | Acción | Roles |
|---|---|---|
| `audit:entry` | `list` | `admin` |
| `audit:entry` | `view` | `admin`, `auditor` |

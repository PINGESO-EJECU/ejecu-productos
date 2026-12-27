# Arquitectura del servicio de productos

Documento de apoyo para la revisión del Hito 2. Explica cómo está construido el
servicio y refleja el estado actual de `main`: lógica real en `service`,
persistencia PostgreSQL con `goose`, imágenes de producto, configuración,
observabilidad y CI. El contrato sigue siendo la **v1**: SKU autogenerado e
inmutable, departamento, costo unitario con IVA, tipo de impuesto e imágenes.

## Alcance actual

Implementado en `main`:

- Lógica real en `internal/service` y persistencia PostgreSQL con `pgxpool` y
  migraciones `goose`.
- Migraciones `00001_esquema_inicial.sql`, `00002_catalogo_inicial.sql`,
  `00003_producto_imagenes.sql` y
  `00004_categorias_nombre_sin_mayusculas.sql`.
- Configuración fail-fast con `config.Cargar()`.
- Observabilidad con `slog` JSON, `X-Request-Id`, `/healthz` y `/readyz`.
- Imagen principal de producto: metadata en PostgreSQL y bytes en un almacén
  local detrás de `AlmacenImagenes`.
- Autenticación JWT contra `AUTH_JWKS_URL` y autorización por permiso con
  `x-permiso`; `GET` públicos para invitados y escrituras bajo
  `productos:administrar`.
- Contrato OpenAPI generado desde los structs de Huma y validado con `oasdiff`.
- Pipeline de CI con calidad, seguridad e imagen.

Pendiente para el cierre del hito:

- Pruebas e2e contra PostgreSQL real con Testcontainers, golden determinista y
  evidencia en rojo al romper el lock o `UNIQUE(sku)`.
- Tabla/migración de auditoría.
- Migrar las consultas de `pgx` a `sqlc` (deuda documentada).
- CORS para el frontend cuando se integre en el ensamblaje.

## Capas

```mermaid
flowchart LR
    Cliente --> Handler
    Handler --> Service
    Service --> Store
    Service --> Imagenes[AlmacenImagenes]
    Store --> DB[(PostgreSQL)]
    Imagenes --> Archivos[(Archivos locales / volumen)]
```

| Capa | Paquete | Responsabilidad | Lo que no hace |
|---|---|---|---|
| Handler | `internal/api` | Traduce HTTP a tipos de dominio, valida contra el contrato, arma respuestas RFC 9457 y sirve/subir imagen | Reglas de negocio, SQL |
| Service | `internal/service` | Valida invariantes (precio de venta, imagen real), genera la clave de almacenamiento y coordina store + imágenes | Conocer HTTP o SQL |
| Store | `internal/store` | Acceso a PostgreSQL (`AlmacenProductos`), bytes de imágenes (`AlmacenImagenes`) y traducción de errores de base a errores de dominio | Reglas de negocio |

En runtime `cmd/api/main.go` arma `service.Nuevo(store.Nuevo(pool), almacenImagenes)`
y todo pasa por PostgreSQL. `store.NuevaMemoria()` y `store.NuevaMemoriaImagenes()`
quedan para tests y `cmd/codegen`; no se usan en producción.

El handler no llama directo al store: las capas existen para que las reglas de
negocio se prueben sin HTTP ni base de datos, y para que el almacenamiento se
pueda cambiar sin tocar el contrato.

## Imágenes de producto

Productos es dueño de la imagen principal y de su metadata:

- En `Producto` se exponen `imagen_url` (URL absoluta y versionada con
  `?v=<hash>`) e `imagen_alt` (texto alternativo opcional), ambos de solo
  lectura.
- `POST /api/productos/{id}/imagen` recibe `multipart/form-data` con `archivo`
  (obligatorio) y `alt` (opcional). Valida los bytes reales con
  `http.DetectContentType` + `image.DecodeConfig`: solo JPEG o PNG, máximo 5 MB.
- La clave la genera el servidor como
  `productos/<producto_id>/<sha256>.<ext>`; nunca usa el nombre de archivo del
  cliente. El almacén local valida que la clave no escape del directorio base y
  escribe con archivo temporal + `rename`.
- Metadata en `producto_imagenes` (clave, content type, tamaño, hash, alt,
  `es_principal` con índice único parcial por producto).
- `DELETE /api/productos/{id}/imagen` elimina la metadata y el archivo; es
  idempotente si el producto no tiene imagen.
- `GET /api/productos/{id}/imagen?v=<hash>` devuelve los bytes con `ETag`,
  `Cache-Control`, `X-Content-Type-Options: nosniff` y `304` si coincide
  `If-None-Match`.

**Ensamblaje:** `PUBLIC_BASE_URL` debe ser el origen público del gateway (por
ejemplo `https://api.ejecu.cl`) y no debe cambiar el prefijo `/api/productos`,
porque las URLs se arman como
`<PUBLIC_BASE_URL>/api/productos/<id>/imagen?v=<hash>`.

**Visibilidad con auth:** el `GET` de la imagen se mantiene público porque la
vitrina y Catálogo necesitan mostrar la imagen sin sesión de admin; cuando entre
la autenticación, `POST` y `DELETE` exigirán el permiso `productos:administrar`.

Dos subidas simultáneas al mismo producto pueden dejar un archivo huérfano en
disco si una reemplaza a la otra antes de que termine la limpieza best-effort.
El riesgo está anotado en [`modos-de-falla.md`](./modos-de-falla.md).

## Autenticación y permisos

- `internal/autenticacion` valida el JWT con `keyfunc` contra `AUTH_JWKS_URL`,
  acepta firma `EdDSA` o `RS256`, exige `iss`, `aud`, `exp` y `sub`, y lee los
  permisos del claim `permisos []string`. `AUTH_ISSUER` y `AUTH_AUDIENCE`
  (`productos`) se validan al arrancar.
- `internal/sesion` obtiene el token desde `Authorization: Bearer` o desde la
  cookie `sesion` (en ese orden) y lo guarda en el contexto junto al
  `X-Request-Id`.
- `internal/api/autorizacion.go` registra los middlewares `credenciales` y
  `autorizar`. Cada operación protegida declara `x-permiso` y añade `401`/`403`
  al contrato. Sin token o con token inválido responde `401`; con token válido
  sin el permiso responde `403`. Si no hay validador, falla cerrado (`401`).
- **Invitados:** `GET /api/productos`, `GET /api/productos/{id}`,
  `GET /api/departamentos`, `GET /api/departamentos/{id}`,
  `GET /api/categorias`, `GET /api/categorias/{id}` y
  `GET /api/productos/{id}/imagen` son públicos. Las escrituras (productos,
  catálogos e imágenes) exigen `productos:administrar`.
- `cmd/identidad-dev` (perfil `dev`) emite tokens y sirve un JWKS local para
  probar sin esperar al servicio de Identidad; no entra en la imagen de
  producción.

## El contrato como artefacto

El contrato **no se escribe a mano**. Los structs de `internal/api/productos.go`
son la fuente de verdad y `cmd/codegen` genera `contracts/openapi.yaml`, que se
commitea.

```mermaid
flowchart LR
    Structs[Huma structs] --> Codegen[cmd/codegen] --> YAML[contracts/openapi.yaml]
    YAML --> Consumidores[clientes generados]
```

Consecuencias:

- El contrato y el código no pueden divergir: el CI corre `pnpm codegen` y falla
  si el YAML commiteado no coincide con los structs.
- Un cambio incompatible se detecta con `oasdiff breaking` contra `main`.
- Los servicios consumidores generan su cliente desde ese YAML, así que los
  nombres de los campos son una interfaz pública.

Detalle no obvio: OpenAPI no permite declarar el `format` de los ítems de un
array desde un tag de Go. Por eso `Producto`, `CrearProductoBody` y
`ActualizarProductoBody` implementan `TransformSchema` y marcan
`categoria_ids[].format = uuid` sobre el esquema ya generado, sin cambiar el
tipo Go (`[]string`).

## Flujo de una petición

Ejemplo: `POST /api/productos`.

1. El mux enruta a la operación Huma registrada en `register.go`
   (`operationId: crear-producto`).
2. Huma valida el cuerpo contra el contrato: campos obligatorios,
   `format: uuid` en `departamento_id` y en `categoria_ids`, `enum` de
   `tipo_impuesto`, `minItems` y `uniqueItems` de categorías y `minimum` de
   `costo_unitario` y `precio_venta`. Si algo falla responde `422` sin llegar al
   handler. `sku` no existe en el cuerpo: enviarlo también da `422`
   (`unexpected property`).
3. El handler delega en `service`, que valida la invariante de precio y llama al
   store. `store.Postgres` abre una transacción, incrementa el secuencial del
   departamento con `UPDATE departamentos SET ultimo_secuencial = ultimo_secuencial + 1 ... RETURNING`,
   valida las categorías, inserta el producto y la tabla puente. El lock de la
   fila del departamento serializa las altas concurrentes del mismo
   departamento; `UNIQUE(sku)` es la red de seguridad final.
4. Si todo está bien devuelve `201` con el producto y la cabecera `Location`.

Si la creación incluye imagen, el frontend hace una segunda llamada a
`POST /api/productos/{id}/imagen` con multipart. El alta del producto y la
subida de la imagen son operaciones separadas: si la subida falla, el producto
queda creado sin imagen y se puede reintentar.

Todos los errores usan `application/problem+json` (RFC 9457), que Huma emite por
defecto. No hay formato de error propio.

## Endpoints

| `operationId` | Método | Ruta | Códigos |
|---|---|---|---|
| `listar-departamentos` | `GET` | `/api/departamentos` | `200` |
| `obtener-departamento` | `GET` | `/api/departamentos/{id}` | `200`, `404` |
| `crear-departamento` | `POST` | `/api/departamentos` | `201`, `422` |
| `actualizar-departamento` | `PATCH` | `/api/departamentos/{id}` | `200`, `404`, `422` |
| `eliminar-departamento` | `DELETE` | `/api/departamentos/{id}` | `204`, `404`, `422` |
| `listar-categorias` | `GET` | `/api/categorias` | `200` |
| `obtener-categoria` | `GET` | `/api/categorias/{id}` | `200`, `404` |
| `crear-categoria` | `POST` | `/api/categorias` | `201`, `422` |
| `actualizar-categoria` | `PATCH` | `/api/categorias/{id}` | `200`, `404`, `422` |
| `eliminar-categoria` | `DELETE` | `/api/categorias/{id}` | `204`, `404`, `422` |
| `crear-producto` | `POST` | `/api/productos` | `201`, `422` |
| `listar-productos` | `GET` | `/api/productos` | `200`, `422` |
| `obtener-producto` | `GET` | `/api/productos/{id}` | `200`, `404`, `422` |
| `actualizar-producto` | `PATCH` | `/api/productos/{id}` | `200`, `404`, `422` |
| `eliminar-producto` | `DELETE` | `/api/productos/{id}` | `204`, `404`, `422` |
| `subir-imagen-producto` | `POST` | `/api/productos/{id}/imagen` | `200`, `404`, `413`, `415`, `422` |
| `obtener-imagen-producto` | `GET` | `/api/productos/{id}/imagen` | `200`, `304`, `404`, `422` |
| `eliminar-imagen-producto` | `DELETE` | `/api/productos/{id}/imagen` | `204`, `404`, `422` |

Ninguna operación devuelve `409`: el SKU lo genera el servicio dentro de la
transacción, así que no hay conflicto por un SKU enviado por el cliente. El
`PATCH` no acepta `sku` ni `departamento_id`, porque ambos son inmutables.

Filtros del listado: `categoria_id` (UUID de una categoría), `departamento_id`
(UUID del departamento) y `permite_venta`. El filtro de categoría es singular a
propósito; el producto guarda una lista.

`DELETE` es **baja lógica** en productos: marca `activo = false`. El producto deja
de listarse y de responderse por ID, pero no se borra. Repetir el `DELETE` es
idempotente.

En departamentos y categorías el `DELETE` es **físico** y solo procede si ningún
producto los referencia; si está en uso responde `422`. El `codigo` del
departamento es inmutable porque forma el prefijo del SKU.

## Estado actual y pendientes

| Componente | Implementado en Hito 2 | Pendiente |
|---|---|---|
| Persistencia | `store.Postgres` con `pgxpool` y migraciones `goose` | — |
| SKU autogenerado | `UPDATE ... RETURNING` en la misma transacción + `UNIQUE(sku)` | — |
| Existencia de departamento | `422` + FK a `departamentos` | — |
| Categorías | `422` con detalle por índice + tabla puente con FK | — |
| Imagen principal | `producto_imagenes` + `AlmacenImagenes` local + endpoints | Definir producción (volumen local vs S3/MinIO) |
| Permisos | JWT contra JWKS, cookie/Bearer y `x-permiso`; matriz en `acceso_test.go` | CORS y permisos de lectura si el equipo decide cerrar los `GET` |
| Trazabilidad | `X-Request-Id`, logs JSON, `/healthz`, `/readyz` | Auditoría de escrituras |
| Pruebas | Unitarias y fakes SQL | e2e con PostgreSQL real, golden y prueba en rojo |
| Consultas | `pgx` directo | Migración a `sqlc` |

## Modelo de datos actual

Definido en `apps/api/db/migrations/`:

- `00001_esquema_inicial.sql`: `departamentos` (con `ultimo_secuencial`),
  `categorias`, `productos` con `precio_venta` nullable y CHECK de precio
  requerido, y `producto_categorias` con FK `ON DELETE CASCADE` hacia productos y
  `ON DELETE RESTRICT` hacia categorías.
- `00002_catalogo_inicial.sql`: catálogo de referencia idempotente (BEB/Bebidas,
  HOG/Hogar, Cafetería/Cocina).
- `00003_producto_imagenes.sql`: metadata `producto_imagenes` con índice único
  parcial `(producto_id) WHERE es_principal`.
- `00004_categorias_nombre_sin_mayusculas.sql`: índice único sobre
  `lower(nombre)` de `categorias`, para que "Cocina" y "cocina" no coexistan.

Resumen de las tablas principales:

```sql
CREATE TABLE departamentos (
    id               uuid PRIMARY KEY,
    codigo           text NOT NULL UNIQUE,
    nombre           text NOT NULL,
    ultimo_secuencial bigint NOT NULL DEFAULT 0 CHECK (ultimo_secuencial >= 0)
);

CREATE TABLE productos (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sku             text NOT NULL UNIQUE,
    departamento_id uuid NOT NULL REFERENCES departamentos(id),
    nombre          text NOT NULL,
    descripcion     text NOT NULL DEFAULT '',
    costo_unitario  bigint NOT NULL CHECK (costo_unitario >= 0),
    precio_venta    bigint NULL CHECK (precio_venta IS NULL OR precio_venta >= 0),
    tipo_impuesto   text NOT NULL CHECK (tipo_impuesto IN ('IVA','EXENTO')),
    permite_venta   boolean NOT NULL,
    activo          boolean NOT NULL DEFAULT true,
    creado_en       timestamptz NOT NULL DEFAULT now(),
    actualizado_en  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_productos_precio_venta_requerido
        CHECK (NOT permite_venta OR (precio_venta IS NOT NULL AND precio_venta > 0))
);

CREATE TABLE producto_imagenes (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    producto_id   uuid NOT NULL REFERENCES productos(id) ON DELETE CASCADE,
    clave         text NOT NULL UNIQUE,
    content_type  text NOT NULL,
    tamano        bigint NOT NULL CHECK (tamano > 0),
    hash          text NOT NULL,
    alt           text NULL,
    es_principal  boolean NOT NULL DEFAULT false,
    creado_en     timestamptz NOT NULL DEFAULT now()
);
```

La PK compuesta de `producto_categorias` es la segunda línea de defensa del
`uniqueItems` del contrato. `costo_unitario` y `precio_venta` son `bigint` en
pesos con IVA incluido, nunca `float`.

## Modos de falla y capa que los cubre

| Falla | Contrato | Service | Base de datos |
|---|---|---|---|
| `categoria_ids` vacío | `minItems: 1` | — | — |
| `categoria_ids` con duplicados | `uniqueItems: true` | — | PK compuesta |
| `categoria_ids` con UUID inexistente | solo formato | `422` | FK |
| `departamento_id` inexistente | solo formato | `422` | FK |
| `tipo_impuesto` inválido | `enum` | — | `CHECK` |
| Dos altas simultáneas en el mismo departamento | — | transacción + lock del contador | `UNIQUE(sku)` |
| `costo_unitario` negativo | `minimum: 0` | — | `CHECK (costo_unitario >= 0)` |
| Producto a la venta sin precio | — | `422` | `CHECK` de precio |
| Imagen inválida / muy grande / tipo no soportado | `multipart` | `422` / `413` / `415` | `CHECK (tamano > 0)` |

El detalle y cómo se verifica cada uno está en
[`modos-de-falla.md`](./modos-de-falla.md).

## Decisiones adoptadas

Cerradas por el equipo y reflejadas en el contrato v1:

- **SKU autogenerado e inmutable por departamento**: `<CODIGO>-<SECUENCIAL>`.
- **Departamento**: `departamento_id` UUID obligatorio, inmutable y filtrable;
  el catálogo se publica en `GET /api/departamentos`.
- **Costo unitario con IVA**: `costo_unitario` `int64`, `minimum: 0`.
- **Tipo de impuesto**: `enum IVA | EXENTO`.
- **Categorías como lista simple**: `categoria_ids []string` de UUIDs, con el
  catálogo publicado en `GET /api/categorias` y `422` si un id no existe.
- **Una instancia por cliente**: single-tenant, sin `cliente_id`.
- **Imagen principal**: la gestiona Productos; archivo local detrás de
  `AlmacenImagenes`; `GET` público y escritura administrativa cuando exista auth.

El detalle y las preguntas que siguen abiertas están en
[`decisiones.md`](./decisiones.md) y
[`requerimientos-productos.md`](./requerimientos-productos.md).

### Preguntas abiertas

1. El formato del SKU por instancia (separador y cantidad de dígitos), que hoy
   es fijo.
2. Si más adelante habrá varias imágenes por producto (la tabla ya tiene
   `es_principal`, pero el contrato expone solo la principal).
3. Si producción usará volumen local o un almacén de objetos como S3/MinIO.

## Estructura de paquetes

```text
apps/api/
├── cmd/api/            # arranque, /healthz, /readyz, apagado ordenado
├── cmd/codegen/        # genera contracts/openapi.yaml desde los structs
├── cmd/identidad-dev/  # emisor JWT/JWKS solo para desarrollo
├── cmd/migrate/        # aplica migraciones goose
├── db/migrations/      # 00001 esquema, 00002 catálogo, 00003 imágenes, 00004 categorías
├── internal/api/       # structs Huma, handlers, middleware, auth y salud
├── internal/autenticacion/ # validación JWT/JWKS y emisor de prueba
├── internal/config/    # configuración fail-fast
├── internal/sesion/    # token desde cookie/Bearer y credenciales en contexto
├── internal/service/   # reglas de negocio y validación de imágenes
└── internal/store/     # PostgreSQL, almacén de imágenes y fakes de prueba
```

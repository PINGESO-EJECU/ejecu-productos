# Modos de falla del servicio de productos

Este documento sigue la regla del DAS: antes de programar algo que se prueba
aislado, se escriben las fallas posibles, qué las impide y cómo se verifican.
Refleja el estado del Hito 2 en `main`: PostgreSQL con `goose`, lógica real en
`service` + `store`, e imagen principal de producto.

## Resumen

| Caso | Capa que lo previene | Respuesta esperada | Verificación |
|---|---|---|---|
| Secuencial de SKU duplicado (concurrente) | Transacción con `UPDATE departamentos ... RETURNING` + `UNIQUE(sku)` | Altas concurrentes serializadas por fila; sin `409` | N `POST` simultáneos al mismo departamento: N SKUs distintos |
| `departamento_id` inexistente | Store + FK de `productos` | `422` | `POST` con un UUID válido pero inexistente |
| `categoria_ids` con UUID inexistente | Store + FK de la tabla puente | `422` con detalle por índice | `POST`/`PATCH` con un UUID válido pero inexistente |
| `categoria_ids` vacío | Contrato Huma (`minItems:"1"`) | `422` | `POST` con `categoria_ids: []` |
| `categoria_ids` con duplicados | Contrato Huma (`uniqueItems:"true"`) + PK de la tabla puente | `422` | `POST` con el mismo UUID dos veces |
| `costo_unitario` negativo o decimal | Contrato Huma (`int64`, `minimum:"0"`) + `CHECK` | `422` | `POST` con `-1` y con `1.5` |
| `precio_venta` negativo | Contrato Huma (`int64`, `minimum:"0"`) + `CHECK` | `422` | `POST` con `precio_venta: -1` |
| Producto a la venta sin precio | Service (invariante `permite_venta ⇒ precio > 0`) + `CHECK` | `422` | `POST`/`PATCH` con `permite_venta: true` y sin precio |
| `tipo_impuesto` inválido | Contrato Huma (`enum`) + `CHECK` | `422` | `POST` con `"OTRO"` |
| Intento de fijar o cambiar el SKU o el departamento | Contrato Huma (`sku`/`departamento_id` fuera de los cuerpos) | `422` `unexpected property` | `POST` y `PATCH` con `sku` o `departamento_id` |
| Imagen con tipo no soportado | Service (`DetectContentType` + `DecodeConfig`) | `415` | `POST` de imagen con texto o SVG |
| Imagen vacía o corrupta | Service (`DecodeConfig`) | `422` | `POST` de archivo vacío o PNG truncado |
| Imagen demasiado grande | Handler + service (`MaxImagenBytes`) | `413` | `POST` de archivo de más de 5 MB |
| Dos subidas simultáneas al mismo producto | Upsert de metadata + limpieza best-effort | Última gana; puede quedar archivo huérfano | Anotado abajo; no bloquea la operación |
| Escritura sin token o token inválido | Middleware `autorizar` + validador JWT | `401` | Matriz en `acceso_test.go` (sin token, expirado, otra llave, otra audiencia) y e2e, sección 6 |
| Escritura con token sin `productos:administrar` | Middleware `autorizar` (`x-permiso`) | `403` | Perfiles `sin-permisos` y token con otro permiso en `acceso_test.go` y e2e, sección 6 |
| `GET` de invitado | Operaciones sin `x-permiso` | `200` sin token | `GET` de productos, catálogos e imagen en `acceso_test.go` |
| Vender con `permite_venta=false` | Service del flujo de venta (fuera de este servicio) | Lo define ventas; no se usa `409` | Cuando exista el endpoint de venta |
| Código de departamento o nombre de categoría duplicado | `UNIQUE` en PostgreSQL + store; en categorías, índice único sobre `lower(nombre)` | `422` con detalle en `body.codigo` o `body.nombre` | `POST` repetido; `PATCH` de categoría a un nombre existente; altas simultáneas (sección 14) |
| `DELETE` de departamento o categoría en uso | FK `RESTRICT` + store | `422` | Eliminar `BEB` o una categoría con productos |
| `GET`/`PATCH`/`DELETE` de catálogo inexistente | Store (`pgx.ErrNoRows` / 0 filas) | `404` | Usar un UUID válido inexistente |
| Costo visible para un usuario sin permiso (front) | Hook de `listado-productos` (`productos:administrar`) | La tarjeta no muestra el costo; la API sí lo entrega | `listado-productos.test.tsx`, sección 15 |
| Respuesta atrasada de un filtro anterior (front) | Hook de `listado-productos` (consulta vigente + cancelación) | Se ignora; no cambia la lista ni muestra error | `listado-productos.test.tsx`, sección 15 |
| Alta o edición enviada dos veces por doble clic (front) | Hook de `formulario-producto` (bloqueo inmediato) | Una sola petición | `formulario-producto.test.tsx`, sección 16 |
| Formulario visible sin permiso (front) | Vista de `formulario-producto` (`productos:administrar`) | Un aviso en vez del formulario; la API responde `403` igual | `formulario-producto.test.tsx`, sección 16 |
| La API no responde al guardar (front) | Cliente de `formulario-producto` (límite de 15 segundos) | Se corta, se avisa y se conserva lo escrito | `formulario-producto.test.tsx`, sección 16 |

## 1. Secuencial de SKU duplicado (concurrente)

**Por qué pasa.** El SKU no lo elige el cliente: lo genera el servicio con un
secuencial por departamento. Dos creaciones simultáneas en el mismo departamento
podrían intentar usar el mismo número.

**Cómo se previene.**
- El secuencial se obtiene dentro de la **misma transacción** que inserta el
  producto: `UPDATE departamentos SET ultimo_secuencial = ultimo_secuencial + 1 ... RETURNING`.
  PostgreSQL bloquea la fila del departamento hasta el `COMMIT`, así que las
  altas concurrentes del mismo departamento quedan serializadas.
- Si el departamento no existe, el `UPDATE` devuelve 0 filas y se responde
  `422` sin consumir ningún secuencial.
- `UNIQUE(sku)` queda como red de seguridad final: una violación `23505` se
  traduce a `ErrSKUConflicto` y, si ocurriera, respondería error interno `500`.
  Este contrato **no devuelve `409`** ni reintenta automáticamente, porque el
  SKU no viene del cliente.

**Cómo se verifica en e2e.**
- Lanzar N `POST /api/productos` concurrentes al mismo departamento con nombres
  distintos.
- El reporte determinista debe mostrar N productos creados y N SKUs distintos,
  todos con el mismo prefijo y secuenciales contiguos.
- Implementado en `apps/api/e2e` (20 altas simultáneas, golden en
  `e2e/testdata/escenario.golden.md`).
- Verificado rompiendo la protección (27-12-2026): con el contador sin
  incremento (`SET ultimo_secuencial = ultimo_secuencial`), el e2e falla con
  SKU faltantes (`BEB-000001` … `BEB-000020`), la siguiente alta rechazada por
  `UNIQUE(sku)` y el reporte distinto del golden. Se revirtió el cambio.

## 2. `departamento_id` inexistente

**Por qué pasa.** `format: uuid` solo valida la sintaxis; el departamento puede no
existir.

**Cómo se previene.**
- El store intenta incrementar `departamentos.ultimo_secuencial`; si no existe,
  devuelve `ErrDepartamentoNoExiste` y el handler responde `422`.
- En la base, `productos.departamento_id` tiene FK contra `departamentos`.

**Cómo se verifica en e2e.**
- `POST` con un UUID bien formado que no exista → `422` con detalle
  `"El departamento indicado no existe."`.
- Confirmar que no se consumió ningún secuencial del departamento.

## 3. `categoria_ids` con un UUID inexistente

**Por qué pasa.** Igual que el caso anterior: el formato es válido, el dato no
existe.

**Cómo se previene.**
- El store valida cada `categoria_id` dentro de la transacción y responde `422`
  con un detalle por índice (`CategoriasInexistentesError`).
- La FK de `producto_categorias(producto_id, categoria_id)` es la garantía en la
  base.

**Cómo se verifica en e2e.**
- `POST` con un UUID aleatorio bien formado → `422` con detalle en
  `body.categoria_ids[0]`.
- `PATCH` con un `categoria_ids` que incluya un id inexistente → `422`.

## 4. `categoria_ids` vacío

**Por qué pasa.** El cliente envía `[]` o no envía el campo.

**Cómo se previene.** Contrato: `required:"true"` y `minItems:"1"`. Huma rechaza
antes del handler, así que el service solo recibe arrays no vacíos.

**Cómo se verifica en e2e.** `POST` con `[]` → `422`; `POST` sin el campo → `422`.

## 5. `categoria_ids` con duplicados

**Por qué pasa.** El cliente repite el mismo UUID.

**Cómo se previene.** `uniqueItems:"true"` en el contrato, y en la base la PK
compuesta de la tabla puente.

**Cómo se verifica en e2e.** `POST` con el mismo UUID dos veces → `422`; insertar
dos veces la relación directo en la base y confirmar que la PK falla.

## 6. `costo_unitario` o `precio_venta` negativos o decimales

**Por qué pasa.** El cliente envía un número negativo o con decimales.

**Cómo se previene.** Contrato: `int64` y `minimum:"0"` en ambos campos. Un
decimal no entra en `int64`, así que Huma responde `422`. En la base,
`CHECK (costo_unitario >= 0)` y `CHECK (precio_venta IS NULL OR precio_venta >= 0)`.

**Cómo se verifica en e2e.** `POST` con `-1` → `422`; `POST` con `1.5` → `422`;
lo mismo con `precio_venta`.

## 7. `tipo_impuesto` inválido

**Por qué pasa.** El cliente envía un valor fuera del catálogo (`OTRO`,
`iva`, vacío).

**Cómo se previene.** El contrato declara `enum: [IVA, EXENTO]`; Huma responde
`422`. En la base, `CHECK (tipo_impuesto IN ('IVA','EXENTO'))`.

**Cómo se verifica en e2e.** `POST` con `"OTRO"` → `422`; omitir el campo → `422`.

## 8. Intento de fijar o cambiar el SKU o el departamento

**Por qué pasa.** Un cliente acostumbrado al modelo anterior envía `sku` en el
`POST` o intenta cambiar `sku`/`departamento_id` por `PATCH`.

**Cómo se previene.**
- `sku` **no existe** en `CrearProductoBody` ni en `ActualizarProductoBody`, y
  `departamento_id` tampoco está en el `PATCH`: cambiarlo cambiaría el prefijo del
  SKU.
- Huma rechaza campos desconocidos: responde `422` con `"unexpected property"`
  indicando el campo.
- El `UPDATE` de `productos` no incluye `sku` ni `departamento_id`.

**Cómo se verifica en e2e.**
- `POST /api/productos` con `sku` en el cuerpo → `422` con `body.sku`.
- `PATCH /api/productos/{id}` con `sku` o con `departamento_id` → `422`.
- `GET` posterior: el SKU y el departamento originales no cambiaron.

## 9. Intento de vender un producto con `permite_venta=false`

**Por qué pasa.** Un flujo de venta intenta usar un producto no habilitado.

**Cómo se previene.** Este servicio expone `permite_venta` como dato autoritativo;
la regla pertenece al service del flujo de venta, que consulta el producto antes
de confirmar.

**Cómo se verifica en e2e.** Cuando exista el endpoint de venta: intentar vender
un producto con `permite_venta=false` y verificar el rechazo definido por ese
contrato. Este servicio no expone endpoint de venta ni usa `409`.

## 10. Producto a la venta sin precio

**Por qué pasa.** El cliente envía `permite_venta: true` sin `precio_venta`, o
intenta habilitar la venta por `PATCH` de un producto que nunca tuvo precio.

**Cómo se previene.**
- El service aplica la invariante: si `permite_venta` es `true`, `precio_venta`
  debe existir y ser mayor que cero (y el `CHECK` de PostgreSQL la respalda).
- En el `PATCH` se evalúa sobre el **estado final**: se aplican los cambios a una
  copia y recién ahí se valida.
- No hay default al costo: sin precio no se puede vender.

**Cómo se verifica en e2e.**
- `POST` con `permite_venta: true` y sin `precio_venta` → `422` con
  `body.precio_venta`.
- `POST` con `precio_venta: 0` y `permite_venta: true` → `422`.
- Crear con `permite_venta: false` y sin precio → `201` con `precio_venta: null`.
- `PATCH { "permite_venta": true }` sobre un producto sin precio → `422`.
- `PATCH { "precio_venta": 1500, "permite_venta": true }` → `200`.

## 11. Subida de imagen inválida

**Por qué pasa.** El cliente puede mentir en el `Content-Type` o en la extensión
del archivo, mandar un SVG, un archivo vacío o uno truncado.

**Cómo se previene.**
- El handler lee como máximo `MaxImagenBytes + 1` (5 MB); si el archivo declara
  más, responde `413` antes de leerlo completo.
- El service valida los bytes reales con `http.DetectContentType` y
  `image.DecodeConfig`: solo JPEG o PNG válidos; archivo vacío/corrupto → `422`,
  tipo no soportado → `415`.
- El nombre original del cliente se ignora; la clave es
  `productos/<producto_id>/<sha256>.<ext>`. El almacén local rechaza claves que
  escapan del directorio base y escribe con temporal + `rename`.
- `GET` de la imagen devuelve `X-Content-Type-Options: nosniff`.

**Cómo se verifica.** Tests de service y API cubren archivo vacío, texto, PNG
truncado, más de 5 MB, `alt` de más de 200 caracteres, reemplazo y `DELETE`
idempotente (`204` dos veces). El e2e (sección 7) repite el ciclo completo contra
PostgreSQL y disco reales, y confirma que un archivo rechazado no toca la imagen
que ya estaba.

## 12. Dos subidas simultáneas al mismo producto

**Qué pasa.** Dos `POST /api/productos/{id}/imagen` concurrentes escriben dos
claves distintas en disco y luego hacen upsert de la metadata. El índice único
parcial `producto_id WHERE es_principal` garantiza que quede **una sola imagen
principal** en la base.

**Efecto tolerable.** El archivo de la subida que perdió la carrera puede quedar
**huérfano en disco**: la limpieza de la imagen anterior es best-effort y no se
puede garantizar entre dos procesos concurrentes. No afecta la respuesta ni la
imagen servida; se documenta como deuda para una limpieza periódica o un
almacén con recolección de basura.

## 13. Acceso sin token o sin permiso

**Qué pasa.** Un cliente intenta una escritura sin sesión, con un JWT expirado,
con firma de otra llave, de otra audiencia, mal formado, o con un token válido
pero sin `productos:administrar`. También puede intentar leer como invitado.

**Cómo se previene.**
- Cada operación protegida declara `x-permiso: productos:administrar` y
  `Errors: [401, 403]`. Los `GET` de productos, departamentos, categorías e
  imágenes no tienen `x-permiso` y son públicos.
- `credenciales` lee el token de `Authorization: Bearer` o de la cookie
  `sesion`; `autorizar` valida firma (`EdDSA`/`RS256`), `iss`, `aud`, `exp` y
  `sub` contra el JWKS de `AUTH_JWKS_URL`.
- Sin token, con token inválido o sin validador configurado → `401`. Token
  válido sin el permiso → `403`. Ambos errores usan `application/problem+json`
  y no loguean el token.

**Cómo se verifica.** `internal/api/acceso_test.go` prueba la matriz de
perfiles (`admin`, `sin-permisos` y token con otro permiso), tokens expirados,
firma de otra llave, otra audiencia, token mal formado, cookie `sesion`, falla
cerrada sin validador, JWKS caído y los `GET` públicos de invitado.

**Cómo se verifica en e2e.**
- 6 tokens que no permiten escribir contra las 11 escrituras de la API: `401` o
  `403` según el caso, y los `GET` responden `200` sin token.
- Después de los rechazos, el producto y los catálogos siguen iguales y no se
  consumió ningún correlativo.
- Verificado rompiendo la protección (28-12-2026): sin la revisión del permiso en
  `autorizar`, el e2e falla porque los tokens sin `productos:administrar` crean,
  cambian y borran datos. Se revirtió el cambio.

## 14. Categorías repetidas con altas simultáneas

**Por qué pasa.** Dos personas crean la misma categoría al mismo tiempo, o con
distintas mayúsculas (`Perfumes` y `PERFUMES`). Si solo se consultara antes de
insertar, ambas pasarían la revisión.

**Cómo se previene.** El índice único sobre `lower(nombre)` (migración `00004`)
deja entrar una sola. La violación `23505` se traduce a `422` en `body.nombre`.

**Cómo se verifica en e2e.** 10 `POST` simultáneos del mismo nombre, la mitad en
mayúsculas: un `201` y nueve `422` (sección 9 del golden).

## 15. Listado de productos en el front

**Qué puede pasar.**
- Un usuario sin `productos:administrar` ve el costo en pantalla.
- Los filtros cambian rápido, la respuesta del primero llega al final y la
  pantalla muestra productos que no corresponden al filtro elegido.
- La petición que se cancela al cambiar de filtro se muestra como un error.

**Cómo se previene.** En `use-listado-productos.ts`:
- El costo solo llega a la vista si `permisos` incluye `productos:administrar`.
- Cada consulta deja de estar vigente cuando cambia el filtro: se cancela, y
  tanto su respuesta como su error se ignoran.

**Límite conocido.** Ocultar el costo es solo visual: `GET /api/productos` es
público y devuelve `costo_unitario`.

**Cómo se verifica.** `listado-productos.test.tsx`, con MSW. Verificado rompiendo
la protección (01-01-2027); se revirtieron todos los cambios:

| Cambio a propósito | Prueba que falla |
|---|---|
| Mostrar siempre el costo | «lo oculta sin ese permiso» |
| Quitar la vigencia y la cancelación | «ignora una respuesta atrasada», «ignora un error atrasado» y «una petición cancelada no muestra error ni Reintentar» |
| Quitar solo la vigencia | «una petición cancelada no muestra error ni Reintentar» |
| Quitar solo la cancelación | «una petición cancelada no muestra error ni Reintentar» |

## 16. Formulario de producto en el front

**Qué puede pasar.**
- Un doble clic en Guardar crea dos productos, cada uno con su SKU.
- Un usuario sin `productos:administrar` ve el formulario.
- La API no responde y la pantalla queda bloqueada en «Guardando…».
- Cambia el producto recibido y se guardan datos del anterior en el nuevo.
- Otra persona cambió el producto, y al guardar de nuevo se pisa su cambio.

**Cómo se previene.** En `componentes/formulario-producto/`:
- El bloqueo de envío es una `ref`, que cambia al instante. Un estado de React
  espera al próximo dibujo y deja pasar el segundo clic.
- Sin el permiso, el formulario no se monta ni se piden los catálogos.
- Toda petición se corta a los 15 segundos y se trata como falla de red.
- Cada producto monta su propio formulario (`key` con su `id`).
- Solo se envía lo que cambió. Después de guardar, se compara con lo que devolvió
  la API.

**Límites conocidos.**
- Si la respuesta de un alta se pierde, el producto pudo quedar creado. El aviso
  pide revisar el listado, pero el contrato no permite detectar un alta repetida.
- Si dos personas cambian el mismo campo, gana la última que guarda.
- La revisión de permiso es solo visual: la protección real es la de la sección 13.

**Cómo se verifica.** `formulario-producto.test.tsx`, con MSW. Verificado rompiendo
la protección (01-01-2027); se revirtieron todos los cambios:

| Cambio a propósito | Prueba que falla |
|---|---|
| Quitar el bloqueo de envío | «un doble clic envía una sola vez» y «mientras guarda ignora otro envío y no deja cancelar» |
| Bloquear con un estado en vez de la `ref` | «un doble clic envía una sola vez» |
| Quitar la revisión de permiso | «sin productos:administrar muestra un aviso y no llama a la API» |
| Quitar el límite de tiempo | «corta a los 15 segundos sin respuesta y lo trata como falla de red» |
| Quitar la `key` por producto | «carga el nuevo sin mezclar datos ni errores del anterior» y «al pasar de editar a crear queda vacío» |
| Comparar con el producto original tras guardar | «después de guardar compara con lo que devolvió la API» |

## Esquema actual

Estado en `apps/api/db/migrations/`:

```sql
-- 00001_esquema_inicial.sql
CREATE TABLE departamentos (
    id                uuid PRIMARY KEY,
    codigo            text NOT NULL UNIQUE,
    nombre            text NOT NULL,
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

-- 00003_producto_imagenes.sql
CREATE TABLE producto_imagenes (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    producto_id  uuid NOT NULL REFERENCES productos(id) ON DELETE CASCADE,
    clave        text NOT NULL UNIQUE,
    content_type text NOT NULL,
    tamano       bigint NOT NULL CHECK (tamano > 0),
    hash         text NOT NULL,
    alt          text NULL,
    es_principal boolean NOT NULL DEFAULT false,
    creado_en    timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX producto_imagen_unica_principal
    ON producto_imagenes (producto_id)
    WHERE es_principal;
```

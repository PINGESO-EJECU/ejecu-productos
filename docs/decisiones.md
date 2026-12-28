# Decisiones de modelado

## Estado

Decisiones adoptadas para el **contrato v1** e implementadas en el Hito 2. Cada
punto indica qué se decidió, dónde vive en el contrato y qué implica en la base
de datos. Las secciones 1 a 8 conservan la decisión original; las secciones 9 y
10 documentan imagen/ensamblaje y la revisión de `pnpm audit`.

> Estas decisiones se tomaron antes de habilitar `oasdiff` en CI, que es la
> última ventana para cambiar el contrato sin publicar `/api/v2`.

## 1. SKU autogenerado e inmutable por departamento

**Decisión.** El cliente no envía el SKU. El servicio lo genera con el formato
`<CODIGO_DEPARTAMENTO>-<SECUENCIAL>` (seis dígitos), por ejemplo `BEB-000001`. El
secuencial es propio de cada departamento y el SKU no se modifica nunca.

| Dónde | Efecto |
|---|---|
| `Producto.sku` | `readOnly: true`: se publica en la respuesta |
| `CrearProductoBody` | **no existe** `sku` |
| `ActualizarProductoBody` | **no existe** `sku` ni `departamento_id` |

**Hito 2.** Tabla `departamentos(codigo)`, secuencia por departamento generada
dentro de la misma transacción del `INSERT` y `UNIQUE(sku)` como garantía final.

**Consecuencia.** Un cliente no puede imponer un SKU existente. Importar un
catálogo desde otro sistema requiere un endpoint o proceso aparte, no este
contrato.

## 2. Departamento

**Decisión.** Todo producto pertenece a un departamento. `departamento_id` es un
UUID obligatorio al crear, inmutable después, y filtrable en el listado. El
catálogo se publica en `GET /api/departamentos` (`id`, `codigo`, `nombre`) para
que el front y los servicios consumidores sepan qué id enviar; un id que no
existe responde `422`.

**Implementación.** FK a la tabla `departamentos`. El código que usa el SKU es un
dato del departamento, no se deriva del UUID; el catálogo inicial se carga en la
migración `00002_catalogo_inicial.sql`.

**Abierto.** Si los departamentos viven en otro servicio, hay que decidir si se
validan por API en cada escritura o si se mantiene una copia local.

## 3. Costo unitario con IVA

**Decisión.** El campo se llama `costo_unitario`, es `int64` entero en pesos
chilenos e **incluye IVA**. El servicio no calcula impuestos: informa el valor
final que el negocio define.

**Contrato.** `minimum: 0`. Nunca `float`, ni en el contrato ni en la base.

**Hito 2.** `costo_unitario bigint NOT NULL CHECK (costo_unitario >= 0)`.

## 4. Tipo de impuesto

**Decisión.** `tipo_impuesto` es obligatorio al crear y solo admite `IVA` o
`EXENTO`. No se deduce del costo: un producto puede tener costo y estar exento.

**Contrato.** `enum: [IVA, EXENTO]`, validado por Huma antes del handler.

**Hito 2.** `CHECK (tipo_impuesto IN ('IVA','EXENTO'))` o un enum de PostgreSQL.

## 5. Identificadores

**Decisión.** Todos los identificadores expuestos en la API son **UUID**
(`format: uuid`): `id` del producto, `departamento_id` y cada `categoria_ids`. El
**identificador de negocio es el SKU**, autogenerado e inmutable.

**Motivo.** Los UUID no filtran volumen, no colisionan entre servicios y permiten
componer las APIs en el ensamblaje LPS. El SKU es para humanos y para el negocio,
no para rutas ni claves foráneas.

## 6. Categorización múltiple como lista simple (Opción A)

**Decisión.** `categoria_ids` es un array de UUIDs, obligatorio, con `minItems: 1`
y `uniqueItems: true`. "Lista simple" se interpreta como **array de ids**, no como
objetos anidados con nombre y descripción.

| Opción descartada | Por qué |
|---|---|
| `categoria_id` singular | Migrar después a múltiples rompe el contrato |
| Objetos de categoría anidados | Acopla el contrato a datos de otro servicio |

**Hito 2.** Tabla puente `producto_categorias(producto_id, categoria_id)` con PK
compuesta y FKs, más una tabla `categorias(id, nombre)` en este mismo servicio.

**Dato propio.** Las categorías son de este servicio: el catálogo se publica en
`GET /api/categorias` (`id`, `nombre`) y un `categoria_ids` con un UUID que no
existe responde `422` al crear o actualizar. Los consumidores obtienen los ids de
ese endpoint, no los inventan.

**Cerrado con `oasdiff` activo.** Interpretar la lista como nombres o códigos en
vez de ids sería un cambio incompatible: si se necesita, va en `/api/v2`.

## 7. Una instancia por cliente

**Decisión.** El despliegue es **single-tenant**: cada cliente recibe su propia
instancia con su propia base PostgreSQL. Por eso el contrato **no** incluye
`cliente_id` ni filtros por cliente.

**Si cambia a multi-tenant** hace falta `cliente_id` en todas las tablas, filtros
derivados del JWT y una revisión de permisos: es un contrato nuevo, no un campo
más.

## 8. Precio de venta

**Decisión.** `precio_venta` es un campo **editable** del producto, `int64` en
pesos chilenos con IVA incluido, independiente de `costo_unitario`. El costo es
informativo (márgenes, informes); el precio es lo que se cobra.

**Invariante.** Un producto a la venta necesita precio:

| `permite_venta` | `precio_venta` | ¿Válido? |
|---|---|---|
| `false` | ausente / `null` | sí: borrador |
| `false` | con valor | sí |
| `true` | mayor que cero | sí |
| `true` | ausente / `null` / `0` | **no**: `422` |

En el `PATCH` la invariante se valida sobre el **estado final**, no solo sobre el
body: `{ "permite_venta": true }` falla si el producto no tiene precio.

**No hay default al costo.** Si falta el precio, la creación a la venta falla con
`422`. Nunca se asume `precio_venta = costo_unitario`: dejaría productos
vendibles a margen cero sin que nadie lo note.

**El precio no se borra.** Se define y se puede cambiar; para dejar de vender se
pone `permite_venta=false`. Quitar el precio exigiría distinguir "no enviado" de
"enviado `null`" y no aporta nada al Hito 2.

El contrato **no** declara `precio_venta` como nullable en los cuerpos. Si un
cliente envía `"precio_venta": null` de todos modos, el servicio lo trata como
campo ausente y el precio no cambia; el mock del front hace lo mismo. Hay un test
en cada lado que lo fija.

**Sin regla `precio >= costo`.** Las ofertas y liquidaciones pueden vender bajo el
costo. El margen se muestra, no se impone.

**Contrato.** En el request es opcional; en la respuesta es obligatorio y
`nullable`. Agregarlo así es compatible para `oasdiff`; hacerlo obligatorio en el
body sería un cambio incompatible.

**Hito 2.** `precio_venta bigint NULL CHECK (precio_venta IS NULL OR precio_venta >= 0)`,
más la invariante en el service (un producto a la venta no puede quedar sin
precio).

**Consumidores.** Antes de vender, revisar `permite_venta`; si es `true`,
`precio_venta` está garantizado. Guardar el precio aplicado en la línea de venta
(snapshot).

## 9. Imagen principal de producto

**Decisión.** Productos es dueño de la imagen principal y de su metadata. El
archivo se sube por separado con `POST /api/productos/{id}/imagen` (multipart) y
se sirve con `GET /api/productos/{id}/imagen?v=<hash>`; `DELETE` elimina la
imagen. `Producto` expone `imagen_url` (absoluta y versionada) e `imagen_alt`, ambos de
solo lectura.

- Metadata en `producto_imagenes` con índice único parcial por producto; bytes en
  un almacén local detrás de `AlmacenImagenes` (`IMAGENES_DIR`). La interfaz
  permite cambiar a S3/MinIO sin cambiar el contrato.
- La clave se genera en el servidor (`productos/<uuid>/<sha256>.<ext>`); se
  validan los bytes reales (JPEG/PNG, máximo 5 MB) y se ignora el nombre del
  cliente.
- `PUBLIC_BASE_URL` define el origen de `imagen_url`. En el ensamblaje debe ser
  el origen del gateway y no debe alterar el prefijo `/api/productos`.
- El `GET` de la imagen permanece público porque la vitrina y Catálogo lo
  necesitan; cuando entre auth, `POST` y `DELETE` exigirán
  `productos:administrar`.
- Dos subidas simultáneas al mismo producto pueden dejar un archivo huérfano en
  disco; está documentado como deuda en
  [`modos-de-falla.md`](./modos-de-falla.md).

El detalle completo está en
[`requerimientos-productos.md`](./requerimientos-productos.md) y
[`arquitectura.md`](./arquitectura.md).

## 10. Sin excepción de `pnpm audit`

- **Excepción eliminada:** `GHSA-587h-7wmj-h5pm` se quitó de
  `package.json` (`pnpm.auditConfig.ignoreGhsas`) el 2026-12-27. Según OSV el
  aviso es de `launch-editor`, que Vite incluye, y en la línea 8.1 afecta a las
  versiones anteriores a 8.1.6. Nos aplicaba con Vite 8.1.5 y quedó corregido al
  subir a 8.1.7.
- **Verificación:** `pnpm audit --audit-level high` pasa sin vulnerabilidades
  altas ni críticas. Quedan 3 avisos `moderate` de Vitest 4.1.10
  (`@vitest/mocker`, herramientas de desarrollo; no se distribuyen en el bundle
  de producción), por debajo del umbral del CI.
- **Próxima revisión:** al actualizar Vitest o Vite; si un aviso moderado sube a
  `high` o `critical`, se evalúa actualizar o justificar la excepción.

## 11. Autenticación JWT y permisos

**Decisión.** Productos valida el JWT emitido por Identidad contra su JWKS
(`AUTH_JWKS_URL`) usando `jwt/v5` y `keyfunc/v3`, igual que
`ejecu-catalogo-grupo2`. El token se acepta desde la cookie `sesion` o desde
`Authorization: Bearer` (llamadas entre servicios). Se exigen `iss`, `aud` y
`exp`; los permisos vienen explícitos en `permisos []string`.

- `AUTH_ISSUER` y `AUTH_AUDIENCE` (`productos`) son obligatorias al arrancar.
- **Invitados:** `GET /api/productos`, `GET /api/productos/{id}`,
  `GET /api/departamentos`, `GET /api/categorias` y
  `GET /api/productos/{id}/imagen` son públicos, porque la tienda permite
  navegar sin cuenta.
- **Escrituras:** `POST/PATCH/DELETE` de productos e imágenes exigen
  `productos:administrar`. Cada operación declara `x-permiso` y `401`/`403` en
  el contrato; sin validador o sin token responde `401` (falla cerrado).
- **Por qué `security` no va por operación en v1:** `components.securitySchemes`
  declara `cookieAuth` y `bearerAuth`, pero agregar `security:` por operación
  sobre rutas existentes sin `security:` dispara el error
  `api-security-anonymous-access-removed` en `oasdiff breaking` contra `main`.
  Según el DAS (§1 y §2), el pipeline no se relaja ni se rompe `v1`: queda
  documentado en `x-permiso`/`401`/`403` en `v1`, y `security:` por operación
  entra solo si se publica `/api/v2`.
- **Eliminación de `productos:operar`:** se descartó mantener un permiso
  `productos:operar` porque todos los `GET` actuales son públicos para
  invitados y todas las escrituras son administrativas (`productos:administrar`),
  de modo que ninguna operación del servicio lo exige. Si más adelante se
  agrega una operación no administrativa (por ejemplo importación CSV), se
  incorporará su permiso específico junto con el endpoint.
- `cmd/identidad-dev` sirve un JWKS y tokens de prueba solo en desarrollo.
- `ejecu-catalogo-grupo2` todavía protege sus `GET` con `catalogo:operar`; si
  el invitado navega la vitrina a través de Catálogo, ese grupo debe hacer
  públicos sus `GET` o emitir un token de invitado. En Productos los `GET` ya
  quedaron públicos.

El detalle operativo está en [`arquitectura.md`](./arquitectura.md) y la matriz
de pruebas en `apps/api/internal/api/acceso_test.go`.

## 12. CRUD de departamentos y categorías

**Decisión.** Ambos catálogos tienen CRUD completo (`GET`, `GET /{id}`, `POST`,
`PATCH /{id}` y `DELETE /{id}`). Los `GET` son públicos y las escrituras
exigen `productos:administrar`.

- En departamentos el `codigo` es **inmutable** porque forma el prefijo del SKU
  de sus productos; `PATCH` solo permite cambiar `nombre`.
- `DELETE` es físico y solo procede si ningún producto referencia el
  departamento o la categoría, incluidas las bajas lógicas de productos.
  En ese caso responde `422`; un `id` inexistente responde `404`.
- `codigo` de departamento y `nombre` de categoría son únicos; un duplicado
  responde `422` (el servicio no usa `409`). El nombre de categoría es único
  **sin distinguir mayúsculas**: la migración `00004` crea un índice único sobre
  `lower(nombre)` y `"Cocina"` / `"cocina"` responden `422` en `body.nombre`.
- A diferencia de productos, no se hace baja lógica de catálogos: una categoría
  o departamento sin uso se puede borrar sin romper SKUs ni referencias
  históricas.

## Preguntas abiertas para el equipo

1. **Resuelta:** se implementó `DELETE` físico con `ON DELETE RESTRICT`; si la
   categoría o el departamento tiene productos asociados responde `422`.
2. ¿Se pone un máximo de categorías por producto? Hoy no hay `maxItems`; se puede
   agregar después sin romper compatibilidad.
3. ¿La respuesta debe incluir los nombres de las categorías o solo los UUID?
   Hoy solo UUID en el producto y un catálogo aparte en `GET /api/categorias`.
4. ¿El código del departamento viene de una tabla local o de otro servicio?

Ver también [`modos-de-falla.md`](./modos-de-falla.md).

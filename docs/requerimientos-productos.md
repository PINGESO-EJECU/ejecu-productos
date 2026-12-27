# Levantamiento de requerimientos · Servicio de Productos

Alcance: qué necesita el frontend `vw-imagen-web` del **Servicio de Productos**
(Grupo 3, `ejecu-productos`) para implementar el admin de productos y alimentar
la vitrina (vía Catálogo). Es un levantamiento para conversar con el grupo; no
modifica el contrato vendorizado.

Contrato analizado: `contracts/externos/productos.yaml` (pinned en
`contracts/lock.json`, commit `faf4642`).

## 1. Qué ya entrega el contrato actual

| Recurso                      | Qué hace                                                                                                                    |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `GET /api/categorias`        | Lista categorías `{ id, nombre }` con `total`                                                                               |
| `GET /api/departamentos`     | Lista departamentos `{ id, nombre, codigo }` con `total`                                                                    |
| `GET /api/productos`         | Lista productos **activos**; filtra por `categoria_id`, `departamento_id`, `permite_venta`; devuelve `{ productos, total }` |
| `POST /api/productos`        | Crea producto; SKU autogenerado; devuelve `Producto` + `Location`                                                           |
| `GET /api/productos/{id}`    | Devuelve un producto **activo** por UUID                                                                                    |
| `PATCH /api/productos/{id}`  | Actualización parcial; SKU y departamento inmutables                                                                        |
| `DELETE /api/productos/{id}` | Baja lógica (`activo = false`), 204                                                                                         |

`Producto` trae: `id` (UUID), `sku`, `departamento_id`, `nombre`, `descripcion`,
`categoria_ids`, `costo_unitario`, `precio_venta` (nullable), `tipo_impuesto`
(`IVA`/`EXENTO`), `permite_venta`, `activo`, `creado_en`, `actualizado_en`.

`CrearProductoBody` exige: `departamento_id`, `nombre`, `categoria_ids` (mín. 1),
`costo_unitario`, `tipo_impuesto`, `permite_venta`. `precio_venta` es obligatorio
si `permite_venta = true`; `descripcion` es opcional.

Bien resuelto y no hay que tocar:

- SKU autogenerado e inmutable.
- `precio_venta` nullable y `permite_venta` separado.
- `costo_unitario` como costo, no como precio.
- Errores RFC 9457 (`application/problem+json`).
- Soft delete y `total` en el listado.

## 2. Resumen de brechas

| #   | Necesidad                                         | Estado actual                                      | Prioridad | Impacto                         |
| --- | ------------------------------------------------- | -------------------------------------------------- | --------- | ------------------------------- |
| 1   | Imagen de producto (subir, reemplazar, eliminar)  | Resuelto: Opción B en Productos (ver 3.1)          | Alta      | Card, detalle, tabla admin      |
| 2   | `formato` / contenido (`500 ml`)                  | No existe campo                                    | Alta      | Card, detalle, formulario       |
| 3   | Búsqueda, paginación, orden y productos inactivos | Solo 3 filtros, sin paginar, solo activos          | Alta      | Tabla de inventario admin       |
| 4   | Reactivar un producto dado de baja                | `DELETE` hace soft delete y `activo` es `readOnly` | Media     | Inventario admin                |
| 5   | Auth, permisos y CORS en CRUD                     | Sin `securitySchemes` (README: "sin auth todavía") | Alta      | Proteger admin                  |
| 6   | Importación CSV                                   | No existe endpoint                                 | Media     | Modal "Subir inventario"        |
| 7   | CRUD de categorías/departamentos                  | Resuelto: CRUD completo en Productos (ver 3.7)     | Baja      | Admin de catálogos              |
| 8   | `tipo` (shampoo/serum) y "tipo de cabello"        | No existen; se pueden mapear a categorías          | Baja      | Filtros y chips                 |
| 9   | Stock, stock bajo y alerta de stock               | Es de Stock, no de Productos                       | —         | Coordinación entre servicios    |
| 10  | Marca, retiro/despacho                            | No existen; parecen globales/estáticos             | Baja      | UI, no contrato                 |
| 11  | `info.version`                                    | `dev`                                              | Baja      | Versionado reproducible         |

## 3. Detalle por requerimiento

### 3.1 Imágenes

El mockup muestra:

- Card y detalle con imagen por producto.
- Tabla de inventario con miniatura.
- Formulario con drag & drop, "JPG o PNG · Máximo 5 MB", previsualización y
  "Cambiar imagen".

**Decisión acordada: Opción B — Productos es dueño de la imagen principal y de
su metadata.** Cada grupo no sube archivos a su propio proyecto: el archivo se
sube a Productos y se sirve desde Productos; los demás servicios referencian la
URL.

**Contrato:**

- `Producto` expone dos campos de solo lectura:
  - `imagen_url` (`string | null`, `format: uri`): URL absoluta y versionada de
    la imagen principal, con `?v=<hash>` para cache busting. Es `null` si el
    producto no tiene imagen.
  - `imagen_alt` (`string | null`, `maxLength: 200`): texto alternativo
    opcional. Es `null` si no hay imagen o no se definió.
- `imagen_url` e `imagen_alt` **no** se aceptan en `CrearProductoBody` ni en
  `ActualizarProductoBody`. El alta de imagen es siempre un paso separado
  después de crear el producto.
- `POST /api/productos/{id}/imagen` (`multipart/form-data`):
  - `archivo` (obligatorio, binario): JPG o PNG de hasta 5 MB.
  - `alt` (opcional, texto, máx. 200 caracteres).
  - Reemplaza la imagen principal existente y responde `200` con el `Producto`
    actualizado (incluye la nueva `imagen_url`).
  - Errores: `404` producto inexistente, `413` archivo demasiado grande,
    `415` tipo no soportado, `422` archivo inválido o `alt` demasiado largo.
- `DELETE /api/productos/{id}/imagen`: responde `204`. Es idempotente si el
  producto no tiene imagen; `404` si el producto no existe.
- `GET /api/productos/{id}/imagen?v=<hash>`: público, devuelve los bytes con
  `Content-Type`, `ETag` y `Cache-Control`. Responde `304` si `If-None-Match`
  coincide; `404` si el producto o la imagen no existen.

**Validación y almacenamiento:**

- Se validan los bytes reales (magic bytes + `image.DecodeConfig`), no el
  `Content-Type` declarado ni la extensión del archivo. Solo JPEG y PNG; se
  rechazan SVG y archivos vacíos o corruptos.
- Se ignora el nombre de archivo del cliente. La clave se arma como
  `productos/<producto_id>/<sha256>.<ext>`.
- Metadata en PostgreSQL (`producto_imagenes`: clave, content_type, tamaño,
  hash, alt, `es_principal` con índice único parcial por producto).
- Bytes en almacenamiento local detrás de la interfaz `AlmacenImagenes`,
  configurable con `IMAGENES_DIR` (por defecto `./datos/imagenes`; en Compose
  `/data/imagenes` con volumen `imagenes-datos`). El contrato no depende del
  backend concreto: se puede cambiar a S3/MinIO más adelante sin cambiarlo.
- `PUBLIC_BASE_URL` (por defecto `http://localhost:5131`) define el origen de
  `imagen_url`. En el ensamblaje debe ser el origen público del gateway y no debe
  cambiar el prefijo `/api/productos`.

**Flujo para el frontend:**

1. Crear el producto con `POST /api/productos`.
2. Si hay imagen, llamar `POST /api/productos/{id}/imagen` con multipart.
3. Para cambiar la imagen, volver a llamar `POST /api/productos/{id}/imagen`
   (reemplaza la principal); para quitarla, `DELETE /api/productos/{id}/imagen`.
4. Mostrar `imagen_url` si no es `null`; si es `null`, usar placeholder local.

**Propagación y preguntas restantes:**

- La vitrina consume Catálogo, así que `ItemCatalogo` también debe exponer
  `imagen_url` (y idealmente `imagen_alt`). Sin ese segundo cambio, la tienda no
  ve la imagen. Ventas puede guardar la URL como snapshot en la línea de venta;
  Stock no necesita la imagen.
- El `GET` de la imagen se mantiene público aunque entre auth porque la vitrina y
  Catálogo lo necesitan; `POST` y `DELETE` exigirán `productos:administrar`.
- Queda a definir: si más adelante habrá varias imágenes por producto (la tabla
  ya soporta `es_principal`, pero el contrato solo expone la principal), si
  `imagen_alt` será obligatorio, si se limpiarán archivos cuando se desactive un
  producto, y si producción usará volumen local o S3/MinIO.

### 3.2 `formato` / contenido

El mockup muestra "Formato / contenido" (`500 ml`) en el formulario y lo usa en
la card y el detalle (`VW IMAGEN · 500 ML`). No existe en el contrato.

Propuesta:

```yaml
formato:
  type: string
  maxLength: 50
  examples: ["500 ml", "100 ml"]
  description: Contenido o formato visible del producto.
```

Agregarlo a `Producto`, `CrearProductoBody` y `ActualizarProductoBody`.
Si no se agrega, el frontend tendría que derivarlo de `nombre` (frágil) u
ocultarlo. También debe propagarse a `ItemCatalogo` si se muestra en la vitrina.

### 3.3 Listado del admin: búsqueda, paginación y filtros

El mockup pide:

- Buscar por producto o SKU.
- Filtrar por categoría y por estado de stock.
- Ver todos los productos, incluidos los dados de baja (para gestionar).
- Tabla con imagen, nombre, formato, SKU, precio, stock, estado y editar.

Hoy `GET /api/productos`:

- Filtra solo por `categoria_id`, `departamento_id`, `permite_venta`.
- Devuelve solo activos.
- No tiene búsqueda, paginación ni orden.
- No permite ver inactivos.

Propuesta de query params:

```yaml
- name: q
  in: query
  schema: { type: string }
  description: Busca por nombre o SKU (case-insensitive).
- name: pagina
  in: query
  schema: { type: integer, minimum: 1, default: 1 }
- name: tamano
  in: query
  schema: { type: integer, minimum: 1, maximum: 100, default: 20 }
- name: activo
  in: query
  schema: { type: boolean, default: true }
  description: false permite ver productos dados de baja (solo admin).
- name: orden
  in: query
  schema: { type: string, enum: [nombre, precio_venta, creado_en, actualizado_en] }
- name: direccion
  in: query
  schema: { type: string, enum: [asc, desc], default: asc }
```

La respuesta ya es `{ productos, total }`; con `total` el frontend pagina.
Mantener los filtros actuales (`categoria_id`, `departamento_id`,
`permite_venta`).

Notas:

- "Stock bajo" y "agotado" **no** son filtros de Productos: el stock es de
  Stock/Historial. El frontend debe combinar ambas fuentes o pedir el inventario
  a Historial (`GET /api/inventarios`).
- Los nombres de categoría y departamento se resuelven con
  `GET /api/categorias` y `GET /api/departamentos`; no hace falta embeberlos en
  `Producto` (aunque un `departamento_codigo` ayudaría a mostrar el SKU).
- `GET /api/productos/{id}` hoy solo devuelve activos. Si el admin va a editar
  un producto inactivo, debe poder leerlo (por ejemplo con
  `GET /api/productos/{id}?incluir_inactivos=true` o permitiendo el acceso a
  admin).

### 3.4 Ciclo de vida: activo, borrador y publicado

El mockup muestra "Estado" (Borrador/Activo) y "Visible en la tienda", más un
botón "Publicar producto". El contrato actual solo tiene:

- `activo` (readOnly): `DELETE` lo pone en `false`; no hay forma de volver a
  `true`.
- `permite_venta`: flag de venta.

Y la publicación en la tienda es de **Catálogo**:

- `POST /api/catalogo` con `{ producto_id, visible }` publica un producto.
- `PATCH /api/catalogo/{id}` con `{ visible }` cambia la visibilidad.

**Necesitamos definir:**

1. ¿El "Borrador" es un producto con `activo=true` y `permite_venta=false` que no
   se publicó en Catálogo, o un estado propio en Productos?
2. ¿Se puede reactivar un producto dado de baja? Si sí:
   - Opción A: `POST /api/productos/{id}/reactivar` (recomendado, explícito).
   - Opción B: permitir `PATCH { activo: true }` solo a admin.
3. ¿Quién orquesta "Publicar producto": el frontend llama primero a Productos y
   después a Catálogo? ¿O Catálogo tiene un endpoint que recibe el alta completa?

Recomendación: no duplicar el flag de publicación en Productos. Productos es
dueño de `activo`/`permite_venta`; Catálogo es dueño de `visible`/publicado.

### 3.5 Auth, permisos y CORS

**Implementado en Productos siguiendo el patrón de `ejecu-catalogo-grupo2`:**

- El token JWT se valida contra `AUTH_JWKS_URL` (EdDSA o RS256), con `iss`,
  `aud` (`productos`) y `exp` obligatorios. Se acepta desde la cookie `sesion` o
  desde `Authorization: Bearer`.
- `GET /api/productos`, `GET /api/productos/{id}`, `GET /api/departamentos`,
  `GET /api/categorias` y `GET /api/productos/{id}/imagen` son **públicos**
  para que un invitado pueda navegar la tienda sin cuenta.
- Las escrituras (`POST/PATCH/DELETE` de productos e imágenes) exigen
  `productos:administrar`; cada operación declara `x-permiso` y respuestas
  `401`/`403` RFC 9457.
- El contrato declara `securitySchemes` `cookieAuth` (cookie `sesion`) y
  `bearerAuth`.

| Operación | Permiso |
| --- | --- |
| `GET /api/productos`, `/api/productos/{id}`, catálogos e imagen | público |
| `POST/PATCH/DELETE /api/productos` | `productos:administrar` |
| `POST/DELETE /api/productos/{id}/imagen` | `productos:administrar` |
| Importación CSV | `productos:importar` (pendiente de endpoint) |

Queda como coordinación con otros grupos: si la vitrina consume Catálogo,
`ejecu-catalogo-grupo2` debe hacer públicos sus `GET` o usar un token de
invitado; su `main` actual protege los `GET` con `catalogo:operar`. Además,
cuando la SPA y la API queden en orígenes distintos hay que configurar CORS con
credenciales y el origen exacto; el DAS prefiere mismo origen mediante gateway.

El frontend admin necesita conocer el rol/permisos del usuario. Eso viene de
Identidad (`GET /api/sesiones/actual` o `GET /api/usuarios/{id}`); confirmar que
esa respuesta los incluya.

### 3.6 Importación CSV

El mockup tiene un modal "Subir inventario" con:

- Archivo `.csv`.
- Vista previa con columnas `SKU`, `Producto`, `Precio (CLP)`, `Stock`.
- Validación ("3 filas válidas · Sin errores") y confirmación.

Problemas a resolver:

1. **No existe endpoint.** Propuesta:
   `POST /api/productos/importar` con `multipart/form-data` (archivo) o
   `text/csv`.
2. **El CSV mezcla dos dueños.** `Precio`/`Producto` son de Productos; `Stock`
   es de Stock. Opciones:
   - Productos importa solo datos de producto y Stock expone su propia
     importación de movimientos; el frontend (o un BFF) orquesta ambos.
   - Productos acepta el CSV completo y llama a Stock por dentro (acopla
     servicios; no recomendado sin acuerdo).
   - Un servicio/BFF de importación coordina a los dos.
3. **SKU es autogenerado e inmutable.** El CSV del mockup usa SKU como clave.
   - Para **actualizar** productos existentes, el SKU sirve como clave.
   - Para **crear** productos nuevos no se puede pedir SKU; el CSV tendría que
     traer `departamento_codigo`, `categoria_nombres`/ids, `costo_unitario`,
     `tipo_impuesto`, `permite_venta`, `formato`, etc., y Productos genera el
     SKU.
     Definir si la importación crea, actualiza o ambas cosas.
4. **Validación y errores por fila.** Propuesta de respuesta:

   ```yaml
   ResultadoImportacion:
     type: object
     properties:
       total:
         type: integer
       creados:
         type: integer
       actualizados:
         type: integer
       rechazados:
         type: integer
       errores:
         type: array
         items:
           type: object
           properties:
             fila: { type: integer }
             campo: { type: string }
             mensaje: { type: string }
             valor: { type: string }
   ```

   Conviene un modo `validar` (dry-run) para la vista previa del frontend, o que
   el frontend parsee el CSV y el servidor haga la validación definitiva.

5. **Límites y formato:** encoding UTF-8, delimitador, comillas, tamaño máximo
   y cantidad máxima de filas.
6. **Idempotencia:** aceptar `Idempotency-Key` para que reintentar no duplique
   altas/movimientos.

### 3.7 Categorías y departamentos

**Implementado.** `GET /api/categorias` y `GET /api/departamentos` se acompañan
de `POST`, `GET /{id}`, `PATCH /{id}` y `DELETE /{id}` para ambos catálogos.
Las escrituras exigen `productos:administrar` y los `GET` siguen públicos.

- En departamentos `codigo` es inmutable porque forma el prefijo del SKU; el
  `PATCH` solo cambia `nombre`.
- `DELETE` es físico y solo procede si ningún producto usa el departamento o la
  categoría; si está en uso responde `422`.
- Código de departamento y nombre de categoría son únicos (`422` si se repiten).

### 3.8 Campos del mockup que no van en Productos

| Campo del mockup           | Dueño / decisión                                                                                                                                    |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| Stock / unidades           | **Stock** (`POST /api/v1/movimientos` con `Idempotency-Key`). El alta de producto crea primero en Productos y luego el movimiento inicial en Stock. |
| Alerta de stock bajo       | Stock o configuración de UI; no es dato de Productos.                                                                                               |
| Marca ("VW Imagen")        | Fija en UI si hay una sola marca; agregar `marca` solo si será multimarca.                                                                          |
| Tipo de cabello            | Mapear a categorías ("Cabello liso", "Rulos y ondas", etc.) o agregar atributo si el negocio lo exige.                                              |
| Tipo (`shampoo`/`serum`)   | Metadata de UI; se puede derivar de categoría/nombre. No agregar por ahora.                                                                         |
| Retiro en salón / despacho | Regla global de la tienda; no parece dato por producto.                                                                                             |
| Estado Borrador/Activo     | Ver 3.4: `activo`/`permite_venta` en Productos; `visible` en Catálogo.                                                                              |

### 3.9 Contrato y versionado

- `info.version` es `dev`. El frontend fija por commit SHA; pedir al grupo que
  publique una versión/tag cuando cierre cambios, pero no es bloqueante.
- Al agregar campos o endpoints, actualizar los `examples` y `required`; el
  frontend regenera con `pnpm contratos && pnpm tipos`.
- `DELETE /api/productos/{id}` tiene `description` vacía; conviene documentar la
  baja lógica.
- Opcional: `ETag`/`If-Match` o `version` para evitar pisar cambios concurrentes
  al editar. No es necesario para el MVP.

## 4. Flujos entre servicios que el frontend tendría que orquestar

1. **Alta de producto con stock inicial**
   - `POST /api/productos` → obtiene `id` (UUID).
   - `POST /api/v1/movimientos` en Stock con `producto_id`, cantidad inicial,
     tipo de movimiento e `Idempotency-Key`.
   - Si falla el segundo, el producto queda creado con stock 0; el frontend debe
     mostrar el estado y permitir reintentar.

2. **Publicar en la tienda**
   - `POST /api/catalogo` con `{ producto_id, visible: true }` (permiso
     `catalogo:administrar`).
   - Requiere que el producto tenga `precio_venta` y `permite_venta=true`; si no,
     la publicación debería rechazarse.

3. **Cambiar visibilidad**
   - `PATCH /api/catalogo/{id}` con `{ visible }`.

4. **Importar CSV**
   - Definir si es una llamada a Productos + una a Stock o una coordinación
     aparte (ver 3.6).

5. **Vitrina**
   - Consume `GET /api/catalogo` (`ItemCatalogo`). Catálogo debe propagar
     `imagen_url` e `imagen_alt` desde Productos (y `formato` si se agrega).

6. **Subir imagen de producto**
   - Después de crear o actualizar el producto, el frontend llama a
     `POST /api/productos/{id}/imagen` con el archivo. Si falla la subida, el
     producto queda creado sin imagen y se puede reintentar; al publicar en
     Catálogo, `ItemCatalogo` debe llevar ya la `imagen_url` vigente.

## 5. Lo que el frontend debe cambiar (no es cambio de contrato)

| Pantalla / campo del mockup  | Ajuste necesario                                                                           |
| ---------------------------- | ------------------------------------------------------------------------------------------ |
| Formulario: SKU              | Mostrar solo lectura al editar; no enviarlo; al crear indicar "se genera automáticamente". |
| Formulario: Categoría        | Pasar a selección múltiple (`categoria_ids`, mínimo 1) usando `GET /api/categorias`.       |
| Formulario: Departamento     | Agregar select (`departamento_id`) desde `GET /api/departamentos`; solo editable al crear. |
| Formulario: Costo unitario   | Agregar campo obligatorio (`costo_unitario`); no confundir con precio de venta.            |
| Formulario: Tipo de impuesto | Agregar `IVA`/`EXENTO`.                                                                    |
| Formulario: Permite venta    | Agregar toggle; si es `true`, `precio_venta` debe ser > 0.                                 |
| Formulario: Precio           | Aceptar `null` ("Sin precio") y deshabilitar compra.                                       |
| Formulario: Stock            | Quitar de Productos; mostrar stock desde Stock/Historial y registrar movimiento inicial.   |
| Formulario: Estado/Visible   | Definir contra `activo`/`permite_venta` y Catálogo `visible` (ver 3.4).                    |
| Formulario: Imagen           | Subir con `POST /api/productos/{id}/imagen` (multipart) después de guardar; mostrar `imagen_url` y usar `imagen_alt` opcional. Placeholder si `imagen_url` es `null`. |
| Tabla inventario             | Consumir búsqueda/paginación/`activo`; combinar stock desde Stock/Historial.               |
| Modal importar               | Esperar endpoint de importación; mientras tanto, mantener el modal con datos mock.         |
| Rutas admin                  | Proteger `/admin/*` y `/perfil` con sesión/rol cuando Identidad esté integrado.            |

## 6. Preguntas para el Grupo 3

1. **Respondida:** Productos guarda la imagen principal y su metadata
   (Opción B). Queda confirmar si más adelante se necesitan varias imágenes por
   producto y si producción usará volumen local o S3/MinIO.
2. ¿Agregan `formato` al contrato? ¿Es obligatorio?
3. ¿Pueden agregar `q`, `pagina`, `tamano`, `orden`, `direccion` y `activo` a
   `GET /api/productos`? ¿`GET /api/productos/{id}` permite leer inactivos para
   admin?
4. ¿Cómo se reactiva un producto dado de baja? ¿`activo` deja de ser `readOnly`
   o se agrega un endpoint?
5. **Respondida en Productos:** JWT con cookie `sesion`/Bearer, `GET` públicos
   para invitados (productos, catálogos e imagen) y escrituras bajo
   `productos:administrar`. Pendiente alinear los `GET` de Catálogo si el
   invitado navega por ese servicio.
6. ¿La importación CSV la resuelve Productos, Stock o un BFF? ¿Crea productos,
   actualiza o ambos?
7. ¿Van a exponer `imagen_url`, `imagen_alt` y `formato` en Catálogo
   (`ItemCatalogo`)?
8. **Respondida:** el admin sí necesita crear/editar categorías y departamentos;
   el CRUD está implementado en este servicio (ver 3.7).
9. ¿"Visible en la tienda" se maneja con `POST/PATCH /api/catalogo`?
10. ¿Pueden poner una versión/tag en `info.version` cuando cierren el contrato?

## 7. Orden sugerido

1. Acordar `formato` y la propagación de `imagen_url`/`imagen_alt` en Catálogo
   (el ownership de imagen ya está resuelto con la Opción B).
2. Alinear con Catálogo los `GET` públicos de invitado y CORS.
3. Agregar búsqueda/paginación/inactivos/reactivación.
4. Definir importación CSV (Productos + Stock) y si hay dry-run.
5. Actualizar contrato y regenerar tipos en el frontend.
6. Recién entonces portear el admin real (formulario, tabla, modal).

## 8. Mientras tanto en el frontend

- El admin sigue como placeholder; no hay que bloquear el porteo visual.
- Se puede construir el formulario con los campos que ya existen
  (`nombre`, `descripcion`, `categoria_ids`, `departamento_id`, `costo_unitario`,
  `precio_venta`, `tipo_impuesto`, `permite_venta`) y conectar la subida de
  imagen al nuevo endpoint; quedan TODO `formato`, stock y publicación.
- MSW puede simular `GET/POST/PATCH /api/productos`, categorías y departamentos
  para probar el flujo sin servicios levantados.
- `productosVista` y los assets locales siguen siendo el fallback visual.

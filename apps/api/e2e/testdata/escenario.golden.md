# Escenario e2e: productos contra PostgreSQL real

## 1. Catálogo inicial (migración 00002)

- GET /api/departamentos → 200
- BEB · Bebidas
- HOG · Hogar

## 2. 20 altas simultáneas en BEB

- respuestas: 201 × 20
- SKU distintos: 20 de 20
- rango: BEB-000001 … BEB-000020
- repetidos o huecos: ninguno
- alta en HOG → 201 · HOG-000001

## 3. Rechazos esperados (RFC 9457)

- departamento inexistente → 422
- segunda categoría inexistente → 422 en body.categoria_ids[1]
- a la venta sin precio → 422 en body.precio_venta
- SKU enviado por el cliente → 422 en body.sku
- costo negativo → 422 en body.costo_unitario
- siguiente alta válida en BEB → 201 · BEB-000021

## 4. Actualización sobre BEB-000001

- poner a la venta sin precio → 422 en body.precio_venta
- renombrar y poner a la venta con precio 1500 → 200 · BEB-000001 · "Bebida inicial" · precio 1500 · a la venta: true
- dos PATCH simultáneos (nombre y precio) → 200 y 200 · BEB-000001 · "Bebida renombrada" · precio 2500 · a la venta: true
- precio_venta null → 200 · BEB-000001 · "Bebida renombrada" · precio 2500 · a la venta: true

## 5. Baja lógica de BEB-000001

- DELETE → 204
- GET después del DELETE → 404
- segundo DELETE → 204
- productos activos listados: 21

## 6. Acceso según el token

- alta como admin → 201 · BEB-000022
- sin token: escrituras → 401 × 11
- token expirado: escrituras → 401 × 11
- firma de otra llave: escrituras → 401 × 11
- token de otra audiencia: escrituras → 401 × 11
- token sin permisos: escrituras → 403 × 11
- token con otro permiso: escrituras → 403 × 11
- lecturas sin token → 200 × 6
- el producto sigue igual → 200 · BEB-000022 · "Protegido" · sin precio · a la venta: false
- imagen del producto → 404
- departamentos: 2
- categorías: 2
- siguiente alta como admin → 201 · BEB-000023

## 7. Imagen principal

- alta → 201 · BEB-000024
- GET antes de subirla → 404
- subir PNG → 200 · alt "Foto de prueba"
- GET imagen_url → 200 · image/png · mismos bytes: true
- caché: public, max-age=31536000, immutable
- GET con el ETag recibido → 304
- reemplazar por JPEG → 200 · cambia la URL: true
- GET con el ETag anterior → 200
- subir texto con nombre de imagen → 415
- subir archivo vacío → 422
- subir PNG cortado → 422
- subir más de 5 MB → 413
- después de los rechazos → 200 · image/jpeg · mismos bytes: true
- DELETE → 204
- segundo DELETE → 204
- GET después del DELETE → 404
- el producto sigue activo → 200 · sin imagen: true

## 8. Departamentos

- crear LIM con espacios alrededor del nombre → 201 · LIM · "Limpieza"
- código repetido → 422 en body.codigo
- código en minúsculas → 422 en body.codigo
- nombre con solo espacios → 422 en body.nombre
- cambiar el código → 422 en body.codigo
- primer producto → 201 · LIM-000001
- renombrar → 200 · LIM · "Aseo"
- borrar con un producto activo → 422
- dar de baja el producto → 204
- borrar con el producto dado de baja → 422
- borrar uno sin productos → 204
- GET después de borrarlo → 404
- borrarlo otra vez → 404

## 9. Categorías

- crear → 201 · "Labiales"
- repetida en mayúsculas → 422 en body.nombre
- repetida con tilde en mayúsculas → 422 en body.nombre
- nombre con solo espacios → 422 en body.nombre
- renombrar a una que ya existe → 422 en body.nombre
- 10 altas simultáneas del mismo nombre → 201 × 1, 422 × 9
- cambiar solo sus mayúsculas → 200 · "LABIALES"
- borrar una con productos → 422
- borrar una sin productos → 204
- borrarla otra vez → 404

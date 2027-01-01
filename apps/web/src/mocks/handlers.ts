// Handlers MSW que imitan el contrato v1 de /api/productos, /api/departamentos y
// /api/categorias.
// Reproducen las reglas que el front tiene que manejar: SKU autogenerado por
// departamento, 422 con el campo que falla, 404 si el producto no está, y baja
// lógica en el DELETE.
import { http, HttpResponse } from "msw"
import type {
  ActualizarProducto,
  CrearProducto,
  ListaCategorias,
  ListaDepartamentos,
  ListaProductos,
  Problema,
  Producto,
} from "../api/tipos.ts"
import { departamentos, listaCategorias, productosIniciales } from "./datos.ts"

// Copia de trabajo: los cambios viven en memoria y se pierden al recargar la página.
const productos: Producto[] = structuredClone(productosIniciales)

// Errores con forma RFC 9457 (application/problem+json), como responde Huma.
// `errors` dice a qué campo corresponde cada detalle.
function problema(
  status: number,
  title: string,
  detail: string,
  errors?: Problema["errors"],
) {
  const cuerpo: Problema = { type: "about:blank", status, title, detail, errors }
  return HttpResponse.json(cuerpo, {
    status,
    headers: { "Content-Type": "application/problem+json" },
  })
}

// Mismos 422 que la API, con el campo en `location`.
function problemaPrecio() {
  return problema(
    422,
    "Unprocessable Entity",
    "Un producto a la venta necesita precio de venta.",
    [
      {
        location: "body.precio_venta",
        message: "Falta un precio de venta mayor que cero.",
      },
    ],
  )
}

// undefined si todas las categorías existen.
function problemaCategorias(ids: string[]) {
  const errores = ids.flatMap((id, i) =>
    listaCategorias.some((c) => c.id === id)
      ? []
      : [
          {
            location: `body.categoria_ids[${i}]`,
            message: "La categoría no existe.",
            value: id,
          },
        ],
  )
  if (errores.length === 0) return undefined
  return problema(
    422,
    "Unprocessable Entity",
    "Una o más categorías indicadas no existen.",
    errores,
  )
}

// Siguiente SKU del departamento: <CODIGO>-<6 dígitos>.
function siguienteSku(codigo: string) {
  const usados = productos.filter((p) => p.sku.startsWith(`${codigo}-`)).length
  return `${codigo}-${String(usados + 1).padStart(6, "0")}`
}

// Posición del producto activo con ese id, o -1 si no existe o está dado de baja.
function indiceActivo(id: string | readonly string[] | undefined) {
  return productos.findIndex((p) => p.id === id && p.activo)
}

export const handlers = [
  http.get("*/api/departamentos", () => {
    const cuerpo: ListaDepartamentos = {
      departamentos: [...departamentos].sort((a, b) => a.codigo.localeCompare(b.codigo)),
      total: departamentos.length,
    }
    return HttpResponse.json(cuerpo)
  }),

  http.get("*/api/categorias", () => {
    const cuerpo: ListaCategorias = {
      categorias: [...listaCategorias].sort((a, b) => a.nombre.localeCompare(b.nombre)),
      total: listaCategorias.length,
    }
    return HttpResponse.json(cuerpo)
  }),

  http.get("*/api/productos", ({ request }) => {
    const filtros = new URL(request.url).searchParams
    const categoria = filtros.get("categoria_id")
    const departamento = filtros.get("departamento_id")
    const permiteVenta = filtros.get("permite_venta")

    const resultado = productos.filter(
      (p) =>
        p.activo &&
        (!categoria || p.categoria_ids.includes(categoria)) &&
        (!departamento || p.departamento_id === departamento) &&
        (permiteVenta === null || String(p.permite_venta) === permiteVenta),
    )
    const cuerpo: ListaProductos = { productos: resultado, total: resultado.length }
    return HttpResponse.json(cuerpo)
  }),

  http.post("*/api/productos", async ({ request }) => {
    const datos = (await request.json()) as CrearProducto
    const departamento = departamentos.find((d) => d.id === datos.departamento_id)
    if (!departamento) {
      return problema(422, "Unprocessable Entity", "El departamento indicado no existe.")
    }
    if (
      datos.permite_venta &&
      (datos.precio_venta === undefined || datos.precio_venta <= 0)
    ) {
      return problemaPrecio()
    }
    const sinCategoria = problemaCategorias(datos.categoria_ids)
    if (sinCategoria) return sinCategoria
    const ahora = new Date().toISOString()
    const nuevo: Producto = {
      id: crypto.randomUUID(),
      sku: siguienteSku(departamento.codigo),
      departamento_id: datos.departamento_id,
      nombre: datos.nombre,
      descripcion: datos.descripcion,
      imagen_url: null,
      imagen_alt: null,
      categoria_ids: datos.categoria_ids,
      costo_unitario: datos.costo_unitario,
      precio_venta: datos.precio_venta ?? null,
      tipo_impuesto: datos.tipo_impuesto,
      permite_venta: datos.permite_venta,
      activo: true,
      creado_en: ahora,
      actualizado_en: ahora,
    }
    productos.push(nuevo)
    return HttpResponse.json(nuevo, { status: 201 })
  }),

  http.get("*/api/productos/:id", ({ params }) => {
    const i = indiceActivo(params.id)
    if (i < 0) return problema(404, "Not Found", "El producto no existe.")
    return HttpResponse.json(productos[i])
  }),

  http.patch("*/api/productos/:id", async ({ params, request }) => {
    const i = indiceActivo(params.id)
    const actual = productos[i]
    if (!actual) return problema(404, "Not Found", "El producto no existe.")
    const cambios = (await request.json()) as ActualizarProducto
    // `null` se trata como campo ausente, igual que la API: el precio no se borra.
    const limpios = Object.fromEntries(
      Object.entries(cambios).filter(
        ([, valor]) => valor !== null && valor !== undefined,
      ),
    ) as Partial<Producto>
    // El SKU y el departamento son inmutables: el contrato no los acepta aquí.
    const actualizado: Producto = {
      ...actual,
      ...limpios,
      actualizado_en: new Date().toISOString(),
    }
    if (
      actualizado.permite_venta &&
      (actualizado.precio_venta == null || actualizado.precio_venta <= 0)
    ) {
      return problemaPrecio()
    }
    const sinCategoria = problemaCategorias(actualizado.categoria_ids)
    if (sinCategoria) return sinCategoria
    productos[i] = actualizado
    return HttpResponse.json(actualizado)
  }),

  http.delete("*/api/productos/:id", ({ params }) => {
    const i = indiceActivo(params.id)
    const actual = productos[i]
    if (!actual) return problema(404, "Not Found", "El producto no existe.")
    // Baja lógica: el producto queda guardado pero deja de aparecer.
    productos[i] = { ...actual, activo: false }
    return new HttpResponse(null, { status: 204 })
  }),
]

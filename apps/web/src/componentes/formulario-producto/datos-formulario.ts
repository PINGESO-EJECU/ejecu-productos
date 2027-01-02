// Funciones puras del formulario: valores iniciales, validación, lo que se envía
// y a qué campo va cada error de la API.
import type {
  ActualizarProducto,
  Categoria,
  CrearProducto,
  Problema,
  Producto,
} from "../../api/tipos.ts"

// Los nombres son los del contrato, para ubicar los errores 422. Los montos son
// texto mientras se escriben.
export type Valores = {
  departamento_id: string
  nombre: string
  descripcion: string
  categoria_ids: string[]
  costo_unitario: string
  tipo_impuesto: "" | Producto["tipo_impuesto"]
  permite_venta: boolean
  precio_venta: string
}
export type Campo = keyof Valores
export type Errores = Partial<Record<Campo, string>>

// En el orden de la pantalla: el foco va al primero que tenga error.
export const CAMPOS: Campo[] = [
  "departamento_id",
  "nombre",
  "descripcion",
  "categoria_ids",
  "costo_unitario",
  "tipo_impuesto",
  "permite_venta",
  "precio_venta",
]

export function valoresDe(producto?: Producto): Valores {
  return {
    departamento_id: producto?.departamento_id ?? "",
    nombre: producto?.nombre ?? "",
    descripcion: producto?.descripcion ?? "",
    categoria_ids: producto?.categoria_ids ?? [],
    costo_unitario: producto ? String(producto.costo_unitario) : "",
    tipo_impuesto: producto?.tipo_impuesto ?? "",
    permite_venta: producto?.permite_venta ?? false,
    precio_venta: producto?.precio_venta == null ? "" : String(producto.precio_venta),
  }
}

function errorDeMonto(texto: string) {
  if (!/^\d+$/.test(texto)) return "Escribe un número entero, sin puntos ni signos."
  if (!Number.isSafeInteger(Number(texto))) return "El monto es demasiado grande."
  return undefined
}

function errorDePrecio(valores: Valores, base?: Producto) {
  const texto = valores.precio_venta.trim()
  if (texto === "") {
    if (base && base.precio_venta !== null) {
      return "El precio no se puede borrar. Para dejar de vender, desmarca «A la venta»."
    }
    return valores.permite_venta
      ? "Para poner el producto a la venta, escribe un precio."
      : undefined
  }
  const error = errorDeMonto(texto)
  if (error) return error
  return valores.permite_venta && Number(texto) === 0
    ? "Para poner el producto a la venta, el precio debe ser mayor que cero."
    : undefined
}

// `base` es el producto que se edita; sin él, se está creando.
export function validar(valores: Valores, base?: Producto): Errores {
  const nombre = valores.nombre.trim()
  const errores: Errores = {
    departamento_id:
      !base && !valores.departamento_id ? "Elige un departamento." : undefined,
    nombre:
      nombre === ""
        ? "Escribe el nombre."
        : nombre.length > 200
          ? "El nombre admite hasta 200 caracteres."
          : undefined,
    descripcion:
      valores.descripcion.trim().length > 1000
        ? "La descripción admite hasta 1000 caracteres."
        : undefined,
    categoria_ids:
      valores.categoria_ids.length === 0 ? "Elige al menos una categoría." : undefined,
    costo_unitario:
      valores.costo_unitario.trim() === ""
        ? "Escribe el costo."
        : errorDeMonto(valores.costo_unitario.trim()),
    tipo_impuesto: valores.tipo_impuesto === "" ? "Elige el impuesto." : undefined,
    precio_venta: errorDePrecio(valores, base),
  }
  return Object.fromEntries(Object.entries(errores).filter(([, error]) => error))
}

// Solo se llama con valores ya validados: el impuesto no está vacío.
export function cuerpoCrear(valores: Valores): CrearProducto {
  const precio = valores.precio_venta.trim()
  return {
    departamento_id: valores.departamento_id,
    nombre: valores.nombre.trim(),
    descripcion: valores.descripcion.trim() || undefined,
    categoria_ids: valores.categoria_ids,
    costo_unitario: Number(valores.costo_unitario),
    tipo_impuesto: valores.tipo_impuesto as Producto["tipo_impuesto"],
    permite_venta: valores.permite_venta,
    precio_venta: precio === "" ? undefined : Number(precio),
  }
}

// Compara sin importar el orden de las categorías.
function iguales(a: unknown, b: unknown) {
  const comparable = (v: unknown) => JSON.stringify(Array.isArray(v) ? [...v].sort() : v)
  return comparable(a) === comparable(b)
}

// Solo lo que cambió. El departamento no se envía: es inmutable.
export function cuerpoActualizar(valores: Valores, base: Producto): ActualizarProducto {
  const { departamento_id: _, ...nuevos } = cuerpoCrear(valores)
  const { departamento_id: __, ...actuales } = cuerpoCrear(valoresDe(base))
  const cambios = Object.entries(nuevos).filter(
    ([campo, valor]) => !iguales(valor, actuales[campo as keyof typeof actuales]),
  )
  // Una descripción borrada se envía como "": undefined sería "sin cambios".
  return Object.fromEntries(cambios.map(([campo, valor]) => [campo, valor ?? ""]))
}

// Tras guardar una edición muestra lo que devolvió la API, salvo los campos que
// se siguieron escribiendo mientras tanto.
export function valoresTrasGuardar(
  enviados: Valores,
  actuales: Valores,
  guardado: Producto,
): Valores {
  const escritos = Object.entries(actuales).filter(
    ([campo, valor]) => !iguales(valor, enviados[campo as Campo]),
  )
  return { ...valoresDe(guardado), ...Object.fromEntries(escritos) }
}

export const SIN_DETALLE = "No se pudo guardar. Intenta de nuevo."

// Reparte un 422 entre los campos visibles; lo que no calza va a `generales`.
export function repartirErrores(
  problema: Partial<Problema>,
  enviadas: string[],
  categorias: Categoria[],
  campos: Campo[],
) {
  const porCampo: Errores = {}
  const generales: string[] = []
  for (const { location = "", message } of problema.errors ?? []) {
    const texto = message || problema.detail || SIN_DETALLE
    // "body.nombre" o "body.categoria_ids[2]".
    const [, nombre, indice] = /^body\.(\w+)(?:\[(\d+)\])?$/.exec(location) ?? []
    const campo = campos.find((c) => c === nombre)
    if (!campo) {
      generales.push(texto)
      continue
    }
    const id = indice === undefined ? undefined : enviadas[Number(indice)]
    const categoria = categorias.find((c) => c.id === id)?.nombre
    const detalle = categoria ? `${categoria}: ${texto}` : texto
    porCampo[campo] = porCampo[campo] ? `${porCampo[campo]} ${detalle}` : detalle
  }
  if (!problema.errors?.length) generales.push(problema.detail || SIN_DETALLE)
  return { porCampo, generales }
}

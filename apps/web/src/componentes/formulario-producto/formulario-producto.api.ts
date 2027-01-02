// Único lugar del microcomponente que llama a la API de Productos. La sesión
// viaja en la cookie HttpOnly que agrega el navegador: aquí nunca hay un token.
import createClient from "openapi-fetch"
import type { paths } from "../../api/contrato"
import type {
  ActualizarProducto,
  Categoria,
  CrearProducto,
  Departamento,
  Problema,
  Producto,
} from "../../api/tipos.ts"

export const LIMITE_MS = 15_000

export type Catalogos = { departamentos: Departamento[]; categorias: Categoria[] }

// "red" también incluye el límite de tiempo: en ambos casos no hubo respuesta.
export type Resultado =
  | { tipo: "guardado"; producto: Producto }
  | { tipo: "red" | "sesion" | "permiso" | "eliminado" }
  | { tipo: "datos" | "otro"; problema: Partial<Problema> }

// Corta la petición si la API no responde a tiempo.
async function conLimite<T>(pedir: (signal: AbortSignal) => Promise<T>): Promise<T> {
  const control = new AbortController()
  const reloj = setTimeout(() => control.abort(), LIMITE_MS)
  try {
    return await pedir(control.signal)
  } finally {
    clearTimeout(reloj)
  }
}

type Respuesta = { data?: Producto; error?: unknown; response: Response }

async function clasificar(
  pedir: (signal: AbortSignal) => Promise<Respuesta>,
  editando: boolean,
): Promise<Resultado> {
  let respuesta: Respuesta
  try {
    respuesta = await conLimite(pedir)
  } catch {
    return { tipo: "red" }
  }
  const { data, error, response } = respuesta
  if (data) return { tipo: "guardado", producto: data }
  if (response.status === 401) return { tipo: "sesion" }
  if (response.status === 403) return { tipo: "permiso" }
  // Solo al editar un 404 significa que el producto ya no existe.
  if (response.status === 404 && editando) return { tipo: "eliminado" }
  // Un proxy puede responder algo que no es un problem+json.
  const problema =
    typeof error === "object" && error !== null ? (error as Partial<Problema>) : {}
  return { tipo: response.status === 422 ? "datos" : "otro", problema }
}

export function crearApiFormulario(urlBase: string) {
  const cliente = createClient<paths>({ baseUrl: urlBase })

  return {
    async cargarCatalogos(): Promise<Catalogos> {
      return conLimite(async (signal) => {
        const [departamentos, categorias] = await Promise.all([
          cliente.GET("/api/departamentos", { signal }),
          cliente.GET("/api/categorias", { signal }),
        ])
        if (!departamentos.data || !categorias.data) {
          throw new Error("No se pudieron cargar los catálogos.")
        }
        return {
          departamentos: departamentos.data.departamentos,
          categorias: categorias.data.categorias,
        }
      })
    },

    crear(body: CrearProducto): Promise<Resultado> {
      return clasificar(
        (signal) => cliente.POST("/api/productos", { body, signal }),
        false,
      )
    },

    actualizar(id: string, body: ActualizarProducto): Promise<Resultado> {
      const params = { path: { id } }
      return clasificar(
        (signal) => cliente.PATCH("/api/productos/{id}", { params, body, signal }),
        true,
      )
    },
  }
}

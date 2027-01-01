// Único lugar del microcomponente que llama a la API de Productos.
import createClient from "openapi-fetch"
import type { paths } from "../../api/contrato"
import type { Categoria, Departamento, Producto } from "../../api/tipos.ts"

// Un texto vacío significa "sin filtro".
export type Filtros = {
  departamentoId: string
  categoriaId: string
  venta: "" | "si" | "no"
}

export function crearApiListado(urlBase: string) {
  const cliente = createClient<paths>({ baseUrl: urlBase })

  return {
    async listarProductos(filtros: Filtros, signal: AbortSignal): Promise<Producto[]> {
      const { data } = await cliente.GET("/api/productos", {
        params: {
          query: {
            departamento_id: filtros.departamentoId || undefined,
            categoria_id: filtros.categoriaId || undefined,
            permite_venta: filtros.venta === "" ? undefined : filtros.venta === "si",
          },
        },
        signal,
      })
      if (!data) throw new Error("No se pudieron cargar los productos.")
      return data.productos
    },

    async listarDepartamentos(signal: AbortSignal): Promise<Departamento[]> {
      const { data } = await cliente.GET("/api/departamentos", { signal })
      if (!data) throw new Error("No se pudieron cargar los departamentos.")
      return data.departamentos
    },

    async listarCategorias(signal: AbortSignal): Promise<Categoria[]> {
      const { data } = await cliente.GET("/api/categorias", { signal })
      if (!data) throw new Error("No se pudieron cargar las categorías.")
      return data.categorias
    },
  }
}

// Estado del listado: filtros, búsqueda, página, consultas y permisos.
import { useCallback, useEffect, useMemo, useState } from "react"
import type { Producto } from "../../api/tipos.ts"
import { buscarProductos, paginar } from "./busqueda-local.ts"
import { crearApiListado, type Filtros } from "./listado-productos.api.ts"

const PERMISO_COSTO = "productos:administrar"
const SIN_FILTROS: Filtros = { departamentoId: "", categoriaId: "", venta: "" }

type Consulta<T> =
  { fase: "cargando" } | { fase: "error" } | { fase: "listo"; datos: T[] }

export type FilaProducto = {
  producto: Producto
  departamento: string
  categorias: string
  // undefined si el usuario no tiene permiso para ver el costo.
  costo: number | undefined
}

// Ejecuta una consulta y la repite cuando cambia `pedir`, se reintenta o llega
// otra `version`.
function useConsulta<T>(pedir: (signal: AbortSignal) => Promise<T[]>, version = 0) {
  const [consulta, setConsulta] = useState<Consulta<T>>({ fase: "cargando" })
  const [intento, setIntento] = useState(0)

  useEffect(() => {
    const control = new AbortController()
    // Al cambiar de filtro esta consulta deja de estar vigente: se ignora su
    // respuesta atrasada y también el error que produce cancelarla.
    let vigente = true
    setConsulta({ fase: "cargando" })
    pedir(control.signal).then(
      (datos) => {
        if (vigente) setConsulta({ fase: "listo", datos })
      },
      () => {
        if (vigente) setConsulta({ fase: "error" })
      },
    )
    return () => {
      vigente = false
      control.abort()
    }
  }, [pedir, intento, version])

  const reintentar = useCallback(() => setIntento((n) => n + 1), [])
  return { consulta, reintentar }
}

type Catalogo = Consulta<{ id: string; nombre: string }>

function nombresDe(catalogo: Catalogo, ids: string[]) {
  if (catalogo.fase === "cargando") return "Cargando…"
  if (catalogo.fase === "error") return "No disponible"
  const nombres = catalogo.datos.filter((c) => ids.includes(c.id)).map((c) => c.nombre)
  return nombres.join(", ") || "No disponible"
}

function opcionesDe(catalogo: Catalogo) {
  return catalogo.fase === "listo" ? catalogo.datos : []
}

export function useListadoProductos(
  urlBase: string,
  permisos: string[],
  version?: number,
) {
  const api = useMemo(() => crearApiListado(urlBase), [urlBase])
  const [filtros, setFiltros] = useState(SIN_FILTROS)
  const [busqueda, setBusqueda] = useState("")
  const [paginaPedida, setPaginaPedida] = useState(1)

  const pedirProductos = useCallback(
    (signal: AbortSignal) => api.listarProductos(filtros, signal),
    [api, filtros],
  )
  const productos = useConsulta(pedirProductos, version)
  const departamentos = useConsulta(api.listarDepartamentos)
  const categorias = useConsulta(api.listarCategorias)

  const encontrados =
    productos.consulta.fase === "listo"
      ? buscarProductos(productos.consulta.datos, busqueda)
      : []
  const { elementos, pagina, totalPaginas } = paginar(encontrados, paginaPedida)
  const puedeVerCosto = permisos.includes(PERMISO_COSTO)

  const filas: FilaProducto[] = elementos.map((producto) => ({
    producto,
    departamento: nombresDe(departamentos.consulta, [producto.departamento_id]),
    categorias: nombresDe(categorias.consulta, producto.categoria_ids),
    costo: puedeVerCosto ? producto.costo_unitario : undefined,
  }))

  const filtrosNoDisponibles: string[] = []
  if (departamentos.consulta.fase === "error") filtrosNoDisponibles.push("departamento")
  if (categorias.consulta.fase === "error") filtrosNoDisponibles.push("categoría")

  // Solo repite los catálogos que fallaron; los demás siguen sirviendo.
  function reintentarCatalogos() {
    if (departamentos.consulta.fase === "error") departamentos.reintentar()
    if (categorias.consulta.fase === "error") categorias.reintentar()
  }

  return {
    fase: productos.consulta.fase,
    filas,
    total: encontrados.length,
    hayFiltros: busqueda.trim() !== "" || Object.values(filtros).some((v) => v !== ""),
    filtros,
    busqueda,
    departamentos: opcionesDe(departamentos.consulta),
    categorias: opcionesDe(categorias.consulta),
    filtrosNoDisponibles,
    pagina,
    totalPaginas,
    filtrar(cambio: Partial<Filtros>) {
      setFiltros((actuales) => ({ ...actuales, ...cambio }))
      setPaginaPedida(1)
    },
    buscar(texto: string) {
      setBusqueda(texto)
      setPaginaPedida(1)
    },
    irAPagina: setPaginaPedida,
    reintentar() {
      productos.reintentar()
      reintentarCatalogos()
    },
    reintentarCatalogos,
  }
}

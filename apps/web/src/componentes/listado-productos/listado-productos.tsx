// Vista del listado de productos. El estado y las reglas están en el hook.
import { useEffect, useRef, useState, type ReactNode } from "react"
import type { Producto } from "../../api/tipos.ts"
import type { Filtros } from "./listado-productos.api.ts"
import { useListadoProductos, type FilaProducto } from "./use-listado-productos.ts"

export type ListadoProductosProps = {
  // Origen de la API de Productos, sin "/api". Ejemplo: https://tienda.cl
  urlBase: string
  permisos: string[]
  alSeleccionar?: (producto: Producto) => void
  // Al cambiar, vuelve a pedir los productos y conserva filtros, búsqueda y página.
  version?: number
}

const pesos = new Intl.NumberFormat("es-CL", { style: "currency", currency: "CLP" })

const estiloFoco =
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-700"
const estiloCampo = `mt-1 block w-full rounded border border-gray-400 bg-white p-2 disabled:bg-gray-100 ${estiloFoco}`
const estiloBoton = `rounded border border-gray-400 bg-white px-4 py-2 disabled:opacity-50 ${estiloFoco}`

export function ListadoProductos({
  urlBase,
  permisos,
  alSeleccionar,
  version,
}: ListadoProductosProps) {
  const listado = useListadoProductos(urlBase, permisos, version)
  const { fase, filas, filtros, filtrosNoDisponibles, pagina, totalPaginas } = listado

  // Solo los botones de página llevan al inicio de los resultados. Buscar o
  // filtrar también vuelve a la página 1, pero ahí el foco no se mueve.
  const resultados = useRef<HTMLUListElement>(null)
  const irAlInicio = useRef(false)
  useEffect(() => {
    if (!irAlInicio.current) return
    irAlInicio.current = false
    resultados.current?.focus({ preventScroll: true })
    resultados.current?.scrollIntoView({ block: "start" })
  }, [pagina])

  function cambiarPagina(nueva: number) {
    irAlInicio.current = true
    listado.irAPagina(nueva)
  }

  return (
    <section aria-label="Listado de productos" className="text-gray-900">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Campo etiqueta="Buscar por nombre o SKU">
          <input
            type="search"
            className={estiloCampo}
            value={listado.busqueda}
            onChange={(e) => listado.buscar(e.target.value)}
          />
        </Campo>
        <Campo etiqueta="Departamento">
          <select
            className={estiloCampo}
            disabled={listado.departamentos.length === 0}
            value={filtros.departamentoId}
            onChange={(e) => listado.filtrar({ departamentoId: e.target.value })}
          >
            <option value="">Todos</option>
            <Opciones opciones={listado.departamentos} />
          </select>
        </Campo>
        <Campo etiqueta="Categoría">
          <select
            className={estiloCampo}
            disabled={listado.categorias.length === 0}
            value={filtros.categoriaId}
            onChange={(e) => listado.filtrar({ categoriaId: e.target.value })}
          >
            <option value="">Todas</option>
            <Opciones opciones={listado.categorias} />
          </select>
        </Campo>
        <Campo etiqueta="Venta">
          <select
            className={estiloCampo}
            value={filtros.venta}
            onChange={(e) =>
              listado.filtrar({ venta: e.target.value as Filtros["venta"] })
            }
          >
            <option value="">Todos</option>
            <option value="si">A la venta</option>
            <option value="no">No a la venta</option>
          </select>
        </Campo>
      </div>

      {fase !== "error" && filtrosNoDisponibles.length > 0 && (
        <Aviso
          mensaje={`Filtros no disponibles: ${filtrosNoDisponibles.join(" y ")}.`}
          alReintentar={listado.reintentarCatalogos}
        />
      )}
      {fase === "error" && (
        <Aviso
          mensaje="No se pudieron cargar los productos."
          alReintentar={listado.reintentar}
        />
      )}

      <p role="status" className="my-4 text-sm text-gray-700">
        {fase === "cargando" && "Cargando productos…"}
        {fase === "listo" && textoTotal(listado.total, listado.hayFiltros)}
      </p>

      <ul
        ref={resultados}
        tabIndex={-1}
        aria-label={`Resultados, página ${pagina} de ${totalPaginas}`}
        className={`grid scroll-mt-4 gap-4 sm:grid-cols-2 lg:grid-cols-3 ${estiloFoco}`}
      >
        {filas.map((fila) => (
          <Tarjeta key={fila.producto.id} fila={fila} alSeleccionar={alSeleccionar} />
        ))}
      </ul>

      {totalPaginas > 1 && (
        <nav
          aria-label="Páginas de productos"
          className="mt-4 flex items-center justify-center gap-4"
        >
          <button
            type="button"
            className={estiloBoton}
            disabled={pagina === 1}
            onClick={() => cambiarPagina(pagina - 1)}
          >
            Anterior
          </button>
          <span aria-live="polite">
            Página {pagina} de {totalPaginas}
          </span>
          <button
            type="button"
            className={estiloBoton}
            disabled={pagina === totalPaginas}
            onClick={() => cambiarPagina(pagina + 1)}
          >
            Siguiente
          </button>
        </nav>
      )}
    </section>
  )
}

function textoTotal(total: number, hayFiltros: boolean) {
  if (total === 0) return hayFiltros ? "Sin resultados." : "Sin productos."
  return total === 1 ? "1 producto" : `${total} productos`
}

function Campo({ etiqueta, children }: { etiqueta: string; children: ReactNode }) {
  return (
    <label className="block text-sm font-medium">
      {etiqueta}
      {children}
    </label>
  )
}

function Opciones({ opciones }: { opciones: { id: string; nombre: string }[] }) {
  return opciones.map(({ id, nombre }) => (
    <option key={id} value={id}>
      {nombre}
    </option>
  ))
}

function Aviso({ mensaje, alReintentar }: { mensaje: string; alReintentar: () => void }) {
  return (
    <div
      role="alert"
      className="mt-4 flex flex-wrap items-center gap-3 rounded border border-amber-600 bg-amber-50 p-3"
    >
      <p>{mensaje}</p>
      <button type="button" className={estiloBoton} onClick={alReintentar}>
        Reintentar
      </button>
    </div>
  )
}

function Tarjeta({
  fila,
  alSeleccionar,
}: {
  fila: FilaProducto
  alSeleccionar: ListadoProductosProps["alSeleccionar"]
}) {
  const { producto, departamento, categorias, costo } = fila
  return (
    <li className="flex gap-3 rounded border border-gray-300 p-3">
      <Imagen key={producto.imagen_url} producto={producto} />
      <div className="min-w-0 flex-1 text-sm break-words">
        {alSeleccionar ? (
          <button
            type="button"
            className={`text-left text-base font-semibold underline ${estiloFoco}`}
            onClick={() => alSeleccionar(producto)}
          >
            {producto.nombre}
          </button>
        ) : (
          <p className="text-base font-semibold">{producto.nombre}</p>
        )}
        <p className="text-gray-700">{producto.sku}</p>
        <p>Departamento: {departamento}</p>
        <p>Categorías: {categorias}</p>
        <p className="font-semibold">
          {producto.precio_venta === null
            ? "Sin precio"
            : pesos.format(producto.precio_venta)}
        </p>
        {costo !== undefined && <p>Costo: {pesos.format(costo)}</p>}
        <p>{producto.permite_venta ? "A la venta" : "No a la venta"}</p>
      </div>
    </li>
  )
}

// Si no hay imagen, o no se puede cargar, queda un espacio del mismo tamaño.
function Imagen({ producto }: { producto: Producto }) {
  const [fallo, setFallo] = useState(false)
  const medidas = "size-24 shrink-0 rounded bg-gray-100"
  if (!producto.imagen_url || fallo) {
    return (
      <div
        className={`${medidas} flex items-center justify-center text-xs text-gray-600`}
      >
        Sin imagen
      </div>
    )
  }
  return (
    <img
      src={producto.imagen_url}
      alt={producto.imagen_alt ?? producto.nombre}
      loading="lazy"
      className={`${medidas} object-contain`}
      onError={() => setFallo(true)}
    />
  )
}

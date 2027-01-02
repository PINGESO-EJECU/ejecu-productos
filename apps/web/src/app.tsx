// App de desarrollo: aquí se montan los microcomponentes para probarlos, con los
// mocks (web:dev) o con la API local (web:dev:real). No se publica.
import { useEffect, useRef, useState } from "react"
import type { Producto } from "./api/tipos.ts"
import { FormularioProducto } from "./componentes/formulario-producto/formulario-producto.tsx"
import { ListadoProductos } from "./componentes/listado-productos/listado-productos.tsx"

const PERMISOS_ADMIN = ["productos:administrar"]

export function App() {
  const [esAdmin, setEsAdmin] = useState(false)
  // Lo que muestra el formulario: un producto para editarlo, o uno nuevo.
  const [abierto, setAbierto] = useState<Producto | "nuevo">()
  // Los componentes no se conocen: la app avisa al listado que hay cambios.
  const [version, setVersion] = useState(0)
  const permisos = esAdmin ? PERMISOS_ADMIN : []

  // El formulario está arriba del listado: al abrirlo, el foco lleva la vista a él.
  const panel = useRef<HTMLElement>(null)
  useEffect(() => {
    if (abierto) panel.current?.focus()
  }, [abierto])

  return (
    <main className="mx-auto max-w-5xl p-4 sm:p-6">
      <h1 className="text-2xl font-semibold">Productos · app de desarrollo</h1>
      <label className="my-4 flex items-center gap-2">
        <input
          type="checkbox"
          checked={esAdmin}
          onChange={(e) => setEsAdmin(e.target.checked)}
        />
        Ver como administrador
      </label>
      <button
        type="button"
        className="mb-4 rounded border border-gray-400 bg-white px-4 py-2"
        onClick={() => setAbierto("nuevo")}
      >
        Nuevo producto
      </button>
      {abierto && (
        <section
          ref={panel}
          tabIndex={-1}
          aria-label="Formulario de producto"
          className="mb-6 rounded border border-gray-300 p-4"
        >
          <FormularioProducto
            urlBase={window.location.origin}
            permisos={permisos}
            producto={abierto === "nuevo" ? undefined : abierto}
            alGuardar={() => setVersion((n) => n + 1)}
            alCancelar={() => setAbierto(undefined)}
          />
        </section>
      )}
      <ListadoProductos
        urlBase={window.location.origin}
        permisos={permisos}
        alSeleccionar={setAbierto}
        version={version}
      />
    </main>
  )
}

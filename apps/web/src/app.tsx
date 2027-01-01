// App de desarrollo: aquí se montan los microcomponentes para probarlos, con los
// mocks (web:dev) o con la API local (web:dev:real). No se publica.
import { useState } from "react"
import { ListadoProductos } from "./componentes/listado-productos/listado-productos.tsx"

const PERMISOS_ADMIN = ["productos:administrar"]

export function App() {
  const [esAdmin, setEsAdmin] = useState(false)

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
      <ListadoProductos
        urlBase={window.location.origin}
        permisos={esAdmin ? PERMISOS_ADMIN : []}
      />
    </main>
  )
}

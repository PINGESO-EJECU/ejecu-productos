// Vista del formulario para crear y editar un producto. El estado y las reglas
// están en el hook.
import { useId, type ReactNode } from "react"
import type { Producto } from "../../api/tipos.ts"
import {
  PERMISO,
  puedeAdministrar,
  useFormularioProducto,
} from "./use-formulario-producto.ts"

export type FormularioProductoProps = {
  // Origen de la API de Productos, sin "/api". Ejemplo: https://tienda.cl
  urlBase: string
  permisos: string[]
  // Si viene, se edita ese producto; si no, se crea uno.
  producto?: Producto
  // Recibe el producto tal como lo devolvió la API.
  alGuardar: (producto: Producto) => void
  alCancelar: () => void
}

const estiloFoco =
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-700"
const estiloCampo = `mt-1 block w-full rounded border border-gray-400 bg-white p-2 font-normal aria-invalid:border-red-700 ${estiloFoco}`
const estiloBoton = `rounded border px-4 py-2 disabled:opacity-50 aria-disabled:opacity-50 ${estiloFoco}`

export function FormularioProducto(props: FormularioProductoProps) {
  if (!puedeAdministrar(props.permisos)) {
    return (
      <p
        role="note"
        className="rounded border border-amber-600 bg-amber-50 p-3 text-gray-900"
      >
        Para crear o editar productos necesitas el permiso {PERMISO}.
      </p>
    )
  }
  // Con otro producto, React monta un formulario nuevo: nada pasa del anterior.
  return <Formulario key={props.producto?.id ?? "nuevo"} {...props} />
}

function Formulario({
  urlBase,
  producto,
  alGuardar,
  alCancelar,
}: FormularioProductoProps) {
  const { formulario, editado, catalogos, registrar, errorDe, avisos, ...estado } =
    useFormularioProducto(urlBase, producto, alGuardar)
  const id = useId()
  const { guardando, confirmacion } = estado

  return (
    <form
      ref={formulario}
      noValidate
      aria-label={editado ? "Editar producto" : "Crear producto"}
      className="grid gap-4 text-gray-900"
      onSubmit={(e) => {
        e.preventDefault()
        void estado.enviar()
      }}
    >
      {avisos.length > 0 && (
        <div
          data-foco="avisos"
          tabIndex={-1}
          role="alert"
          className={`rounded border border-red-700 bg-red-50 p-3 ${estiloFoco}`}
        >
          {avisos.map((aviso) => (
            <p key={aviso}>{aviso}</p>
          ))}
        </div>
      )}

      {catalogos.fase === "error" && (
        <div
          role="alert"
          className="flex flex-wrap items-center gap-3 rounded border border-amber-600 bg-amber-50 p-3"
        >
          <p>No se pudieron cargar los departamentos y las categorías.</p>
          <button
            type="button"
            className={`border-gray-400 bg-white ${estiloBoton}`}
            onClick={catalogos.reintentar}
          >
            Reintentar
          </button>
        </div>
      )}

      {editado ? (
        <div className="text-sm">
          <dl className="grid gap-x-4 sm:grid-cols-2">
            <div>
              <dt className="font-medium">SKU</dt>
              <dd>{editado.sku}</dd>
            </div>
            <div>
              <dt className="font-medium">Departamento</dt>
              <dd>
                {catalogos.departamentos.find((d) => d.id === editado.departamento_id)
                  ?.nombre ??
                  (catalogos.fase === "cargando" ? "Cargando…" : "No disponible")}
              </dd>
            </div>
          </dl>
          <p className="mt-1 text-gray-700">
            El SKU y el departamento no se pueden cambiar.
          </p>
        </div>
      ) : (
        <Campo
          etiqueta="Departamento"
          id={`${id}-dep`}
          error={errorDe("departamento_id")}
        >
          {(accesibles) => (
            <select
              className={estiloCampo}
              {...accesibles}
              {...registrar("departamento_id")}
            >
              <option value="">Elige un departamento</option>
              {catalogos.departamentos.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.nombre}
                </option>
              ))}
            </select>
          )}
        </Campo>
      )}

      <Campo etiqueta="Nombre" id={`${id}-nom`} error={errorDe("nombre")}>
        {(accesibles) => (
          <input className={estiloCampo} {...accesibles} {...registrar("nombre")} />
        )}
      </Campo>

      <Campo
        etiqueta="Descripción (opcional)"
        id={`${id}-des`}
        error={errorDe("descripcion")}
      >
        {(accesibles) => (
          <textarea
            rows={3}
            className={estiloCampo}
            {...accesibles}
            {...registrar("descripcion")}
          />
        )}
      </Campo>

      <fieldset
        data-foco="categoria_ids"
        tabIndex={-1}
        aria-describedby={`${id}-cat-error`}
        className={`rounded border border-gray-300 p-3 ${estiloFoco}`}
      >
        <legend className="px-1 text-sm font-medium">Categorías</legend>
        {catalogos.fase === "cargando" && <p>Cargando categorías…</p>}
        <div className="grid gap-2 sm:grid-cols-3">
          {catalogos.categorias.map((c) => (
            <label key={c.id} className="flex items-center gap-2">
              <input type="checkbox" value={c.id} {...registrar("categoria_ids")} />
              {c.nombre}
            </label>
          ))}
        </div>
        <TextoError id={`${id}-cat-error`} error={errorDe("categoria_ids")} />
      </fieldset>

      <div className="grid gap-4 sm:grid-cols-2">
        <Campo
          etiqueta="Costo unitario, con IVA"
          id={`${id}-cos`}
          error={errorDe("costo_unitario")}
          ayuda="En pesos, sin puntos."
        >
          {(accesibles) => (
            <input
              inputMode="numeric"
              autoComplete="off"
              className={estiloCampo}
              {...accesibles}
              {...registrar("costo_unitario")}
            />
          )}
        </Campo>
        <Campo etiqueta="Impuesto" id={`${id}-imp`} error={errorDe("tipo_impuesto")}>
          {(accesibles) => (
            <select
              className={estiloCampo}
              {...accesibles}
              {...registrar("tipo_impuesto")}
            >
              <option value="">Elige el impuesto</option>
              <option value="IVA">Con IVA</option>
              <option value="EXENTO">Exento</option>
            </select>
          )}
        </Campo>
      </div>

      <div>
        <label className="flex items-center gap-2 text-sm font-medium">
          <input
            type="checkbox"
            aria-describedby={`${id}-ven-error`}
            {...registrar("permite_venta", { deps: ["precio_venta"] })}
          />
          A la venta
        </label>
        <TextoError id={`${id}-ven-error`} error={errorDe("permite_venta")} />
      </div>

      <Campo
        etiqueta="Precio de venta, con IVA"
        id={`${id}-pre`}
        error={errorDe("precio_venta")}
        ayuda="En pesos, sin puntos. Obligatorio si está a la venta. Una vez guardado, se puede cambiar pero no borrar."
      >
        {(accesibles) => (
          <input
            inputMode="numeric"
            autoComplete="off"
            className={estiloCampo}
            {...accesibles}
            {...registrar("precio_venta")}
          />
        )}
      </Campo>

      <div className="flex flex-wrap items-center gap-3">
        {/* aria-disabled y no disabled: así el botón no pierde el foco al guardar. */}
        <button
          type="submit"
          aria-disabled={guardando}
          className={`border-blue-700 bg-blue-700 text-white ${estiloBoton}`}
        >
          {guardando ? "Guardando…" : "Guardar"}
        </button>
        <button
          type="button"
          disabled={guardando}
          className={`border-gray-400 bg-white ${estiloBoton}`}
          onClick={alCancelar}
        >
          Cancelar
        </button>
        <p role="status">{confirmacion}</p>
      </div>
    </form>
  )
}

function TextoError({ id, error }: { id: string; error?: string }) {
  return (
    <p id={id} className="mt-1 text-sm font-normal text-red-700">
      {error}
    </p>
  )
}

// Une la etiqueta, la ayuda y el error con su control para el lector de pantalla.
function Campo({
  etiqueta,
  id,
  ayuda,
  error,
  children,
}: {
  etiqueta: string
  id: string
  ayuda?: string
  error?: string
  children: (accesibles: {
    id: string
    "aria-invalid": boolean
    "aria-describedby": string
  }) => ReactNode
}) {
  return (
    <div className="text-sm">
      <label htmlFor={id} className="font-medium">
        {etiqueta}
      </label>
      {children({
        id,
        "aria-invalid": Boolean(error),
        "aria-describedby": `${id}-ayuda ${id}-error`,
      })}
      <p id={`${id}-ayuda`} className="mt-1 text-gray-700">
        {ayuda}
      </p>
      <TextoError id={`${id}-error`} error={error} />
    </div>
  )
}

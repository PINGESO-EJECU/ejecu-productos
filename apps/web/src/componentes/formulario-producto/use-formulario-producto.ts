// Estado del formulario: permiso, catálogos, validación, envío, errores y foco.
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { useForm } from "react-hook-form"
import type { Producto } from "../../api/tipos.ts"
import {
  CAMPOS,
  cuerpoActualizar,
  cuerpoCrear,
  repartirErrores,
  SIN_DETALLE,
  validar,
  valoresDe,
  valoresTrasGuardar,
  type Campo,
  type Valores,
} from "./datos-formulario.ts"
import {
  crearApiFormulario,
  type Catalogos,
  type Resultado,
} from "./formulario-producto.api.ts"

export const PERMISO = "productos:administrar"

// Solo decide qué se muestra; quien protege los datos es la API.
export function puedeAdministrar(permisos: string[]) {
  return permisos.includes(PERMISO)
}

const SIGUE_AQUI = "Lo que escribiste sigue aquí."
const SIN_CATALOGOS: Catalogos = { departamentos: [], categorias: [] }

function mensajeDe(tipo: Exclude<Resultado["tipo"], "guardado" | "datos" | "otro">) {
  switch (tipo) {
    case "sesion":
      return `Tu sesión no está iniciada o venció. Inicia sesión y vuelve a guardar. ${SIGUE_AQUI}`
    case "permiso":
      return `Te falta el permiso ${PERMISO} para guardar productos. ${SIGUE_AQUI}`
    case "eliminado":
      return `Este producto se eliminó mientras lo editabas, así que ya no se puede guardar. ${SIGUE_AQUI}`
    case "red":
      return `No hubo respuesta del servidor. ${SIGUE_AQUI}`
  }
}

function useCatalogos(cargar: () => Promise<Catalogos>) {
  const [fase, setFase] = useState<"cargando" | "error" | "listo">("cargando")
  const [catalogos, setCatalogos] = useState(SIN_CATALOGOS)
  const [intento, setIntento] = useState(0)

  useEffect(() => {
    let vigente = true
    setFase("cargando")
    cargar().then(
      (datos) => {
        if (!vigente) return
        setCatalogos(datos)
        setFase("listo")
      },
      () => {
        if (vigente) setFase("error")
      },
    )
    return () => {
      vigente = false
    }
  }, [cargar, intento])

  const reintentar = useCallback(() => setIntento((n) => n + 1), [])
  return { ...catalogos, fase, reintentar }
}

export function useFormularioProducto(
  urlBase: string,
  producto: Producto | undefined,
  alGuardar: (producto: Producto) => void,
) {
  const api = useMemo(() => crearApiFormulario(urlBase), [urlBase])
  const catalogos = useCatalogos(api.cargarCatalogos)
  // Contra esto se comparan los cambios: el producto recibido y, después de
  // guardar, lo que devolvió la API.
  const [base, setBase] = useState(producto)
  const { register, handleSubmit, reset, setError, getValues, formState } =
    useForm<Valores>({
      defaultValues: valoresDe(producto),
      shouldFocusError: false,
      resolver: (valores) => {
        const errores = Object.entries(validar(valores, base))
        return {
          values: errores.length === 0 ? valores : {},
          errors: Object.fromEntries(
            errores.map(([campo, message]) => [campo, { type: "validacion", message }]),
          ),
        }
      },
    })

  const [avisos, setAvisos] = useState<string[]>([])
  const [confirmacion, setConfirmacion] = useState("")
  const [guardando, setGuardando] = useState(false)
  // Una ref cambia al instante; el estado `guardando` espera al próximo dibujo y
  // dejaría pasar el segundo clic.
  const enviando = useRef(false)

  // Llegó otra versión del mismo producto. Si es la que se acaba de guardar, ya
  // está cargada. Un producto distinto monta un formulario nuevo (ver la vista).
  const conocida = useRef(producto?.actualizado_en)
  useEffect(() => {
    if (!producto || producto.actualizado_en === conocida.current) return
    conocida.current = producto.actualizado_en
    setBase(producto)
    reset(valoresDe(producto))
    setAvisos([])
    setConfirmacion("")
  }, [producto, reset])

  const formulario = useRef<HTMLFormElement>(null)
  const [foco, setFoco] = useState<{ destino: Campo | "avisos" }>()
  useEffect(() => {
    if (!foco) return
    const { destino } = foco
    formulario.current
      ?.querySelector<HTMLElement>(`[data-foco="${destino}"], [name="${destino}"]`)
      ?.focus()
  }, [foco])

  // Al editar, el departamento es solo texto: no puede recibir errores ni foco.
  const campos = base ? CAMPOS.filter((c) => c !== "departamento_id") : CAMPOS

  function enfocarPrimero(conError: object) {
    setFoco({ destino: campos.find((c) => c in conError) ?? "avisos" })
  }

  function avisar(...mensajes: string[]) {
    setAvisos(mensajes)
    setFoco({ destino: "avisos" })
  }

  // undefined si hay errores, que quedan en sus campos.
  function valoresValidos() {
    return new Promise<Valores | undefined>((listo) => {
      void handleSubmit(listo, (errores) => {
        enfocarPrimero(errores)
        listo(undefined)
      })()
    })
  }

  function terminar(enviados: Valores, guardado: Producto) {
    if (base) {
      conocida.current = guardado.actualizado_en
      setBase(guardado)
      reset(valoresTrasGuardar(enviados, getValues(), guardado))
      setConfirmacion(`Se guardaron los cambios de ${guardado.nombre}.`)
    } else {
      // Vacío, para no crear dos veces el mismo producto.
      reset(valoresDe())
      setConfirmacion(`Se creó ${guardado.nombre} con el SKU ${guardado.sku}.`)
    }
    alGuardar(guardado)
  }

  async function guardar(valores: Valores) {
    const cambios = base && cuerpoActualizar(valores, base)
    if (cambios && Object.keys(cambios).length === 0) {
      setConfirmacion("No hay cambios para guardar.")
      return
    }
    const resultado = await (cambios
      ? api.actualizar(base.id, cambios)
      : api.crear(cuerpoCrear(valores)))

    switch (resultado.tipo) {
      case "guardado":
        return terminar(valores, resultado.producto)
      case "datos": {
        const { porCampo, generales } = repartirErrores(
          resultado.problema,
          valores.categoria_ids,
          catalogos.categorias,
          campos,
        )
        for (const campo of campos) {
          const message = porCampo[campo]
          if (message) setError(campo, { type: "api", message })
        }
        setAvisos(generales)
        return enfocarPrimero(porCampo)
      }
      case "otro":
        return avisar(`${resultado.problema.detail || SIN_DETALLE} ${SIGUE_AQUI}`)
      case "red":
        // Sin respuesta no se sabe si alcanzó a crearse.
        return base
          ? avisar(mensajeDe("red"))
          : avisar(
              mensajeDe("red"),
              "El producto pudo haberse creado: revisa el listado antes de intentar de nuevo.",
            )
      default:
        return avisar(mensajeDe(resultado.tipo))
    }
  }

  async function enviar() {
    if (enviando.current) return
    enviando.current = true
    setGuardando(true)
    setAvisos([])
    setConfirmacion("")
    try {
      const valores = await valoresValidos()
      if (valores) await guardar(valores)
    } finally {
      enviando.current = false
      setGuardando(false)
    }
  }

  return {
    formulario,
    editado: base,
    catalogos,
    registrar: register,
    errorDe: (campo: Campo) => formState.errors[campo]?.message,
    avisos,
    confirmacion,
    guardando,
    enviar,
  }
}

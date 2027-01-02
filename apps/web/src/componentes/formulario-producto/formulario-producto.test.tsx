import {
  afterAll,
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest"
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react"
import { http, HttpResponse } from "msw"
import { setupServer } from "msw/node"
import type { Producto } from "../../api/tipos.ts"
import { LIMITE_MS } from "./formulario-producto.api.ts"
import { FormularioProducto } from "./formulario-producto.tsx"

const urlBase = "http://api.prueba"
const ADMIN = ["productos:administrar"]
const departamentos = [
  { id: "dep-beb", codigo: "BEB", nombre: "Bebidas" },
  { id: "dep-lim", codigo: "LIM", nombre: "Limpieza" },
]
const categorias = [
  { id: "cat-caf", nombre: "Cafetería" },
  { id: "cat-hog", nombre: "Hogar" },
]
const cafe: Producto = {
  id: "p-1",
  sku: "BEB-000001",
  departamento_id: "dep-beb",
  nombre: "Café molido",
  descripcion: "Tostado",
  imagen_url: null,
  imagen_alt: null,
  categoria_ids: ["cat-caf"],
  costo_unitario: 9990,
  precio_venta: 15990,
  tipo_impuesto: "IVA",
  permite_venta: true,
  activo: true,
  creado_en: "2026-11-19T12:00:00Z",
  actualizado_en: "2026-11-19T12:00:00Z",
}
const jabon: Producto = {
  ...cafe,
  id: "p-2",
  sku: "LIM-000001",
  departamento_id: "dep-lim",
  nombre: "Jabón",
  descripcion: undefined,
  categoria_ids: ["cat-hog"],
  precio_venta: null,
  permite_venta: false,
}

// Peticiones que llegaron a la API, en orden.
let peticiones: Request[] = []
let enviados: unknown[] = []
const alGuardar = vi.fn()
const alCancelar = vi.fn()

const servidor = setupServer(
  http.get(`${urlBase}/api/departamentos`, () =>
    HttpResponse.json({ departamentos, total: 2 }),
  ),
  http.get(`${urlBase}/api/categorias`, () =>
    HttpResponse.json({ categorias, total: 2 }),
  ),
  http.post(`${urlBase}/api/productos`, async ({ request }) => {
    const cuerpo = (await request.json()) as Partial<Producto>
    enviados.push(cuerpo)
    return HttpResponse.json(
      { ...cafe, id: "p-9", sku: "BEB-000009", ...cuerpo },
      { status: 201 },
    )
  }),
  http.patch(`${urlBase}/api/productos/:id`, async ({ request }) => {
    const cuerpo = (await request.json()) as Partial<Producto>
    enviados.push(cuerpo)
    return HttpResponse.json({ ...cafe, ...cuerpo, actualizado_en: "2027-01-01" })
  }),
)

beforeAll(() => servidor.listen({ onUnhandledRequest: "error" }))
beforeEach(() => {
  peticiones = []
  enviados = []
  alGuardar.mockClear()
  alCancelar.mockClear()
  servidor.events.on("request:start", ({ request }) => void peticiones.push(request))
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  servidor.events.removeAllListeners()
  servidor.resetHandlers()
})
afterAll(() => servidor.close())

const vista = (producto?: Producto, permisos = ADMIN) => (
  <FormularioProducto
    urlBase={urlBase}
    permisos={permisos}
    producto={producto}
    alGuardar={alGuardar}
    alCancelar={alCancelar}
  />
)
async function montar(producto?: Producto) {
  const montado = render(vista(producto))
  await screen.findByLabelText("Cafetería")
  return montado
}
const campo = (nombre: string | RegExp) => screen.getByLabelText<HTMLInputElement>(nombre)
const escribir = (nombre: string | RegExp, value: string) =>
  fireEvent.change(campo(nombre), { target: { value } })
const PRECIO = /^Precio de venta/
const COSTO = /^Costo unitario/
const botonGuardar = () => screen.getByRole("button", { name: /^Guard/ })
const guardar = () => fireEvent.click(botonGuardar())
const errorDe = (nombre: string | RegExp) => {
  const ids = campo(nombre).getAttribute("aria-describedby")!.split(" ")
  return document.getElementById(ids.at(-1)!)!.textContent
}
const errorCategorias = () => {
  const grupo = screen.getByRole("group", { name: "Categorías" })
  return document.getElementById(grupo.getAttribute("aria-describedby")!)!.textContent
}
// El foco se mueve en un efecto, un instante después de dibujar el error.
const esperarFoco = (elemento: () => HTMLElement) =>
  waitFor(() => expect(document.activeElement).toBe(elemento()))
const aviso = async () => (await screen.findByRole("alert")).textContent
const confirmacion = (texto: string | RegExp) => screen.findByText(texto)

function llenar() {
  escribir("Departamento", "dep-beb")
  escribir("Nombre", "Té verde")
  fireEvent.click(campo("Cafetería"))
  escribir(COSTO, "1000")
  escribir("Impuesto", "IVA")
}
const responder = (metodo: "post" | "patch", status: number, cuerpo: object = {}) =>
  servidor.use(
    http[metodo](/\/api\/productos/, () =>
      HttpResponse.json({ status, ...cuerpo }, { status }),
    ),
  )
const escrituras = () => peticiones.filter((p) => p.method !== "GET")

describe("permiso", () => {
  it("sin productos:administrar muestra un aviso y no llama a la API", () => {
    render(vista(undefined, ["ventas:operar"]))
    expect(screen.getByRole("note").textContent).toContain("productos:administrar")
    expect(screen.queryByRole("form")).toBeNull()
    expect(screen.queryByRole("textbox")).toBeNull()
    expect(peticiones).toEqual([])
  })
})

describe("crear", () => {
  it("envía los campos del contrato, avisa y queda vacío", async () => {
    await montar()
    llenar()
    fireEvent.click(campo("Hogar"))
    fireEvent.click(campo("A la venta"))
    escribir(PRECIO, "2000")
    guardar()

    expect(await confirmacion(/Se creó Té verde con el SKU BEB-000009/)).toBeDefined()
    expect(enviados).toEqual([
      {
        departamento_id: "dep-beb",
        nombre: "Té verde",
        categoria_ids: ["cat-caf", "cat-hog"],
        costo_unitario: 1000,
        tipo_impuesto: "IVA",
        permite_venta: true,
        precio_venta: 2000,
      },
    ])
    expect(alGuardar).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: "p-9", sku: "BEB-000009" }),
    )
    expect(campo("Nombre").value).toBe("")
    expect(campo("Cafetería").checked).toBe(false)
    expect(campo("A la venta").checked).toBe(false)
  })

  it("funciona si el catálogo tiene una sola categoría", async () => {
    servidor.use(
      http.get(`${urlBase}/api/categorias`, () =>
        HttpResponse.json({ categorias: [categorias[0]], total: 1 }),
      ),
    )
    await montar()
    llenar()
    guardar()
    await confirmacion(/Se creó/)
    expect(enviados).toEqual([expect.objectContaining({ categoria_ids: ["cat-caf"] })])
  })

  it("exige un precio mayor que cero solo si está a la venta", async () => {
    await montar()
    llenar()
    fireEvent.click(campo("A la venta"))
    guardar()
    await waitFor(() => expect(errorDe(PRECIO)).toContain("escribe un precio"))
    escribir(PRECIO, "0")
    await waitFor(() => expect(errorDe(PRECIO)).toContain("mayor que cero"))
    expect(escrituras()).toEqual([])

    escribir(PRECIO, "")
    fireEvent.click(campo("A la venta"))
    await waitFor(() => expect(errorDe(PRECIO)).toBe(""))
    guardar()
    await confirmacion(/Se creó/)
    expect(enviados[0]).not.toHaveProperty("precio_venta")
  })

  it("lleva el foco al primer campo con error", async () => {
    await montar()
    guardar()
    await esperarFoco(() => campo("Departamento"))
    escribir("Departamento", "dep-beb")
    guardar()
    await esperarFoco(() => campo("Nombre"))
    escribir("Nombre", "Té")
    guardar()
    await esperarFoco(() => screen.getByRole("group", { name: "Categorías" }))
    expect(escrituras()).toEqual([])
  })
})

describe("editar", () => {
  it("muestra el SKU y el departamento sin dejar cambiarlos", async () => {
    await montar(cafe)
    expect(screen.getByText("BEB-000001")).toBeDefined()
    expect(screen.getByText("Bebidas")).toBeDefined()
    expect(screen.queryByLabelText("Departamento")).toBeNull()
    expect(screen.queryByLabelText("SKU")).toBeNull()
    expect(campo("Cafetería").checked).toBe(true)
    expect(campo("Hogar").checked).toBe(false)
  })

  it("envía solo lo que cambió", async () => {
    await montar(cafe)
    escribir(COSTO, "8000")
    fireEvent.click(campo("Hogar"))
    guardar()
    await confirmacion(/Se guardaron los cambios/)
    expect(enviados).toEqual([
      { costo_unitario: 8000, categoria_ids: ["cat-caf", "cat-hog"] },
    ])
  })

  it("sin cambios lo dice y no llama a la API", async () => {
    await montar(cafe)
    guardar()
    expect(await confirmacion("No hay cambios para guardar.")).toBeDefined()
    expect(escrituras()).toEqual([])
    expect(alGuardar).not.toHaveBeenCalled()
  })

  it("dice que el precio no se puede borrar y no lo envía vacío", async () => {
    await montar(cafe)
    expect(screen.getByText(/se puede cambiar pero no borrar/)).toBeDefined()
    fireEvent.click(campo("A la venta"))
    escribir(PRECIO, "")
    guardar()
    await waitFor(() => expect(errorDe(PRECIO)).toContain("no se puede borrar"))
    await esperarFoco(() => campo(PRECIO))
    expect(escrituras()).toEqual([])
  })

  it("permite dejar vacío un precio que nunca existió", async () => {
    await montar(jabon)
    escribir("Nombre", "Jabón líquido")
    guardar()
    await confirmacion(/Se guardaron los cambios/)
    expect(enviados).toEqual([{ nombre: "Jabón líquido" }])
  })

  it("después de guardar compara con lo que devolvió la API", async () => {
    // La respuesta trae también un costo que cambió otra persona.
    servidor.use(
      http.patch(
        `${urlBase}/api/productos/:id`,
        () =>
          HttpResponse.json({
            ...cafe,
            nombre: "Café nuevo",
            costo_unitario: 7000,
            actualizado_en: "2027-01-01",
          }),
        { once: true },
      ),
    )
    await montar(cafe)
    escribir("Nombre", "Café nuevo")
    guardar()
    await confirmacion(/Se guardaron los cambios de Café nuevo/)
    expect(campo(COSTO).value).toBe("7000")

    // Volver al nombre original es un cambio; lo demás no se vuelve a enviar.
    escribir("Nombre", "Café molido")
    guardar()
    await confirmacion(/Se guardaron los cambios de Café molido/)
    expect(enviados).toEqual([{ nombre: "Café molido" }])
  })
})

describe("cambio del producto recibido", () => {
  it("carga el nuevo sin mezclar datos ni errores del anterior", async () => {
    const { rerender } = await montar(cafe)
    escribir("Nombre", "")
    escribir(COSTO, "1")
    guardar()
    await waitFor(() => expect(errorDe("Nombre")).not.toBe(""))

    rerender(vista(jabon))
    await screen.findByLabelText("Hogar")
    expect(campo("Nombre").value).toBe("Jabón")
    expect(errorDe("Nombre")).toBe("")
    expect(campo("Descripción (opcional)").value).toBe("")
    expect(campo(COSTO).value).toBe("9990")
    expect(campo("Cafetería").checked).toBe(false)
    expect(campo("Hogar").checked).toBe(true)
    expect(screen.getByText("LIM-000001")).toBeDefined()

    escribir(COSTO, "5")
    guardar()
    await confirmacion(/Se guardaron/)
    expect(enviados).toEqual([{ costo_unitario: 5 }])
    expect(escrituras()[0]!.url).toBe(`${urlBase}/api/productos/p-2`)
  })

  it("carga una versión más nueva del mismo producto", async () => {
    const { rerender } = await montar(cafe)
    escribir("Nombre", "Sin guardar")
    rerender(vista({ ...cafe, costo_unitario: 1, actualizado_en: "2027-01-02" }))
    expect(campo("Nombre").value).toBe("Café molido")
    expect(campo(COSTO).value).toBe("1")
  })

  it("si recibe de vuelta lo guardado conserva la confirmación", async () => {
    const { rerender } = await montar(cafe)
    escribir("Nombre", "Café nuevo")
    guardar()
    await confirmacion(/Se guardaron/)
    rerender(vista(alGuardar.mock.calls[0]![0] as Producto))
    expect(campo("Nombre").value).toBe("Café nuevo")
    expect(screen.getByText(/Se guardaron/)).toBeDefined()
  })

  it("al pasar de editar a crear queda vacío", async () => {
    const { rerender } = await montar(cafe)
    rerender(vista())
    await screen.findByLabelText("Hogar")
    expect(campo("Nombre").value).toBe("")
    expect(campo("Departamento").value).toBe("")
  })
})

describe("errores 422 de la API", () => {
  it("pone cada error en su campo y el foco en el primero", async () => {
    responder("post", 422, {
      detail: "No usado",
      errors: [
        { location: "body.precio_venta", message: "Precio malo." },
        { location: "body.categoria_ids[1]", message: "La categoría no existe." },
        { location: "body.sku", message: "Propiedad inesperada." },
      ],
    })
    await montar()
    llenar()
    fireEvent.click(campo("Hogar"))
    guardar()

    await waitFor(() => expect(errorDe(PRECIO)).toBe("Precio malo."))
    expect(errorCategorias()).toBe("Hogar: La categoría no existe.")
    expect(await aviso()).toBe("Propiedad inesperada.")
    await esperarFoco(() => screen.getByRole("group", { name: "Categorías" }))
    expect(alGuardar).not.toHaveBeenCalled()

    // Al corregir el campo, su error desaparece.
    escribir(PRECIO, "10")
    await waitFor(() => expect(errorDe(PRECIO)).toBe(""))
  })

  it("sin campo indicado, el mensaje va arriba y recibe el foco", async () => {
    responder("post", 422, { detail: "El departamento indicado no existe." })
    await montar()
    llenar()
    guardar()
    expect(await aviso()).toBe("El departamento indicado no existe.")
    await esperarFoco(() => screen.getByRole("alert"))
  })
})

describe("otros errores", () => {
  it.each([
    [401, "Inicia sesión"],
    [403, "Te falta el permiso productos:administrar"],
    [404, "Este producto se eliminó mientras lo editabas"],
    [500, "No se pudo guardar"],
  ])("%i al editar lo explica y conserva lo escrito", async (estado, mensaje) => {
    responder("patch", estado)
    await montar(cafe)
    escribir("Nombre", "Café nuevo")
    guardar()
    expect(await aviso()).toContain(mensaje)
    expect(campo("Nombre").value).toBe("Café nuevo")
    expect(alGuardar).not.toHaveBeenCalled()
  })

  it("un 404 al crear no habla de un producto eliminado", async () => {
    responder("post", 404, { detail: "Ruta desconocida." })
    await montar()
    llenar()
    guardar()
    expect(await aviso()).toContain("Ruta desconocida.")
  })

  it("entiende una respuesta que no es problem+json", async () => {
    servidor.use(
      http.post(
        `${urlBase}/api/productos`,
        () => new HttpResponse("<h1>Bad gateway</h1>", { status: 502 }),
      ),
    )
    await montar()
    llenar()
    guardar()
    expect(await aviso()).toContain("No se pudo guardar")
  })

  it("si falla la red conserva lo escrito y se puede reintentar", async () => {
    servidor.use(
      http.post(`${urlBase}/api/productos`, () => HttpResponse.error(), { once: true }),
    )
    await montar()
    llenar()
    guardar()
    expect(await aviso()).toMatch(/No hubo respuesta.*pudo haberse creado/)
    expect(campo("Nombre").value).toBe("Té verde")
    expect(campo("Cafetería").checked).toBe(true)

    guardar()
    await confirmacion(/Se creó/)
    expect(screen.queryByRole("alert")).toBeNull()
  })

  it("corta a los 15 segundos sin respuesta y lo trata como falla de red", async () => {
    servidor.use(http.patch(`${urlBase}/api/productos/:id`, () => new Promise(() => {})))
    await montar(cafe)
    escribir("Nombre", "Café nuevo")
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    guardar()
    await vi.waitFor(() => expect(escrituras()).toHaveLength(1))

    // vi.waitFor ya adelantó un poco el reloj: por eso no se prueba al milisegundo.
    expect(LIMITE_MS).toBe(15_000)
    await act(() => vi.advanceTimersByTimeAsync(14_000))
    expect(screen.queryByRole("alert")).toBeNull()
    expect(botonCancelar().disabled).toBe(true)

    await act(() => vi.advanceTimersByTimeAsync(1_000))
    vi.useRealTimers()
    expect(await aviso()).toContain("No hubo respuesta del servidor")
    expect(escrituras()[0]!.signal.aborted).toBe(true)
    expect(campo("Nombre").value).toBe("Café nuevo")
    expect(botonCancelar().disabled).toBe(false)
  })
})

const botonCancelar = () =>
  screen.getByRole<HTMLButtonElement>("button", { name: "Cancelar" })

describe("envío", () => {
  it("un doble clic envía una sola vez", async () => {
    await montar()
    llenar()
    // Los dos clics van en el mismo act: React todavía no redibuja el botón.
    act(() => {
      botonGuardar().click()
      botonGuardar().click()
    })
    await confirmacion(/Se creó/)
    expect(escrituras()).toHaveLength(1)
    expect(alGuardar).toHaveBeenCalledTimes(1)
  })

  it("mientras guarda ignora otro envío y no deja cancelar", async () => {
    let liberar = () => {}
    const espera = new Promise<void>((resolver) => (liberar = resolver))
    servidor.use(
      http.patch(`${urlBase}/api/productos/:id`, async () => {
        await espera
        return HttpResponse.json({ ...cafe, nombre: "Café nuevo" })
      }),
    )
    await montar(cafe)
    escribir("Nombre", "Café nuevo")
    guardar()
    await screen.findByRole("button", { name: "Guardando…" })
    await waitFor(() => expect(escrituras()).toHaveLength(1))
    guardar()
    expect(botonCancelar().disabled).toBe(true)

    liberar()
    await confirmacion(/Se guardaron/)
    expect(escrituras()).toHaveLength(1)
    fireEvent.click(botonCancelar())
    expect(alCancelar).toHaveBeenCalledTimes(1)
  })

  it("usa la cookie del navegador: no agrega ni guarda un token", async () => {
    await montar()
    llenar()
    guardar()
    await confirmacion(/Se creó/)
    const [peticion] = escrituras()
    expect(peticion!.credentials).toBe("same-origin")
    expect(peticion!.headers.has("Authorization")).toBe(false)
    expect(localStorage).toHaveLength(0)
    expect(sessionStorage).toHaveLength(0)
  })
})

describe("catálogos", () => {
  it("si fallan permite reintentar y conserva lo escrito", async () => {
    servidor.use(
      http.get(
        `${urlBase}/api/categorias`,
        () => HttpResponse.json({ status: 500 }, { status: 500 }),
        { once: true },
      ),
    )
    render(vista(cafe))
    expect(await aviso()).toContain("No se pudieron cargar los departamentos")
    escribir("Nombre", "Café nuevo")
    fireEvent.click(screen.getByRole("button", { name: "Reintentar" }))

    expect((await screen.findByLabelText<HTMLInputElement>("Cafetería")).checked).toBe(
      true,
    )
    expect(campo("Nombre").value).toBe("Café nuevo")
    expect(screen.queryByRole("alert")).toBeNull()
  })
})

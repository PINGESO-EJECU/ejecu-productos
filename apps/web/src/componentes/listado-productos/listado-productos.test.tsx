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
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { delay, http, HttpResponse } from "msw"
import { setupServer } from "msw/node"
import type { Producto } from "../../api/tipos.ts"
import { ListadoProductos } from "./listado-productos.tsx"

const urlBase = "http://api.prueba"
const departamentos = [
  { id: "dep-beb", codigo: "BEB", nombre: "Bebidas" },
  { id: "dep-lim", codigo: "LIM", nombre: "Limpieza" },
]
const categorias = [
  { id: "cat-caf", nombre: "Cafetería" },
  { id: "cat-hog", nombre: "Hogar" },
]

function producto(cambios: Partial<Producto>): Producto {
  return {
    id: "p-1",
    sku: "BEB-000001",
    departamento_id: "dep-beb",
    nombre: "Café molido",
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
    ...cambios,
  }
}

const cafe = producto({ categoria_ids: ["cat-caf", "cat-hog"] })
const jabon = producto({
  id: "p-2",
  sku: "LIM-000001",
  departamento_id: "dep-lim",
  nombre: "Jabón líquido",
  categoria_ids: ["cat-hog"],
  precio_venta: null,
  permite_venta: false,
})

const responder = (productos: Producto[]) =>
  HttpResponse.json({ productos, total: productos.length })
const fallar = () => HttpResponse.json({ status: 500 }, { status: 500 })

// Búsquedas (?...) que llegaron a GET /api/productos, en orden.
let consultas: string[] = []

const servidor = setupServer(
  http.get(`${urlBase}/api/departamentos`, () =>
    HttpResponse.json({ departamentos, total: departamentos.length }),
  ),
  http.get(`${urlBase}/api/categorias`, () =>
    HttpResponse.json({ categorias, total: categorias.length }),
  ),
  http.get(`${urlBase}/api/productos`, ({ request }) => {
    const { search, searchParams } = new URL(request.url)
    consultas.push(search)
    const departamento = searchParams.get("departamento_id")
    const categoria = searchParams.get("categoria_id")
    const venta = searchParams.get("permite_venta")
    return responder(
      [cafe, jabon].filter(
        (p) =>
          (!departamento || p.departamento_id === departamento) &&
          (!categoria || p.categoria_ids.includes(categoria)) &&
          (!venta || String(p.permite_venta) === venta),
      ),
    )
  }),
)

const servirProductos = (productos: Producto[]) =>
  servidor.use(http.get(`${urlBase}/api/productos`, () => responder(productos)))

// jsdom no implementa scrollIntoView.
const llevarVista = vi.fn()

beforeAll(() => {
  Element.prototype.scrollIntoView = llevarVista
  servidor.listen({ onUnhandledRequest: "error" })
})
beforeEach(() => {
  llevarVista.mockClear()
  consultas = []
})
afterEach(() => {
  cleanup()
  servidor.resetHandlers()
})
afterAll(() => servidor.close())

const montar = (permisos: string[] = []) =>
  render(<ListadoProductos urlBase={urlBase} permisos={permisos} />)
const elegir = (campo: string, valor: string) =>
  fireEvent.change(screen.getByLabelText(campo), { target: { value: valor } })
const buscar = (texto: string) => elegir("Buscar por nombre o SKU", texto)
const estado = () => screen.getByRole("status").textContent
const tarjetaDe = async (nombre: string) => {
  const tarjeta = (await screen.findByText(nombre)).closest("li")
  if (!tarjeta) throw new Error(`Falta la tarjeta de ${nombre}`)
  return within(tarjeta)
}
// Espera a que los catálogos lleguen y el filtro tenga sus opciones.
const esperarCatalogos = async () => {
  await screen.findByRole("option", { name: "Bebidas" })
  await screen.findByRole("option", { name: "Hogar" })
}

describe("datos de cada producto", () => {
  it("muestra nombre, SKU, departamento, categorías, precio y venta", async () => {
    montar()
    await esperarCatalogos()
    const tarjeta = await tarjetaDe("Café molido")
    expect(tarjeta.getByText("BEB-000001")).toBeDefined()
    expect(tarjeta.getByText("Departamento: Bebidas")).toBeDefined()
    expect(tarjeta.getByText("Categorías: Cafetería, Hogar")).toBeDefined()
    expect(tarjeta.getByText(/^\$\s?15\.990$/)).toBeDefined()
    expect(tarjeta.getByText("A la venta")).toBeDefined()
  })

  it("dice «Sin precio» y «No a la venta» cuando corresponde", async () => {
    montar()
    const tarjeta = await tarjetaDe("Jabón líquido")
    expect(tarjeta.getByText("Sin precio")).toBeDefined()
    expect(tarjeta.getByText("No a la venta")).toBeDefined()
  })

  it("muestra la imagen, o un espacio si no hay o no carga", async () => {
    servirProductos([
      producto({ imagen_url: `${urlBase}/cafe.png`, imagen_alt: "Bolsa de café" }),
      jabon,
    ])
    montar()
    expect((await tarjetaDe("Jabón líquido")).getByText("Sin imagen")).toBeDefined()

    const conImagen = await tarjetaDe("Café molido")
    const imagen = conImagen.getByAltText("Bolsa de café")
    expect(imagen.getAttribute("src")).toBe(`${urlBase}/cafe.png`)
    fireEvent.error(imagen)
    expect(conImagen.getByText("Sin imagen")).toBeDefined()
  })

  it("usa el nombre como texto alternativo si la imagen no trae uno", async () => {
    servirProductos([producto({ imagen_url: `${urlBase}/cafe.png` })])
    montar()
    expect(await screen.findByAltText("Café molido")).toBeDefined()
  })
})

describe("costo", () => {
  it("lo muestra con el permiso productos:administrar", async () => {
    montar(["productos:administrar"])
    const tarjeta = await tarjetaDe("Café molido")
    expect(tarjeta.getByText(/^Costo: \$\s?9\.990$/)).toBeDefined()
  })

  it("lo oculta sin ese permiso", async () => {
    montar(["ventas:operar"])
    await screen.findByText("Café molido")
    expect(screen.queryByText(/costo/i)).toBeNull()
    expect(screen.queryByText(/9\.990/)).toBeNull()
  })
})

describe("selección", () => {
  it("entrega el producto elegido", async () => {
    const alSeleccionar = vi.fn()
    render(
      <ListadoProductos urlBase={urlBase} permisos={[]} alSeleccionar={alSeleccionar} />,
    )
    fireEvent.click(await screen.findByRole("button", { name: "Café molido" }))
    expect(alSeleccionar).toHaveBeenCalledExactlyOnceWith(cafe)
  })

  it("sin alSeleccionar el nombre no es un botón", async () => {
    montar()
    await screen.findByText("Café molido")
    expect(screen.queryByRole("button")).toBeNull()
  })
})

describe("filtros de la API", () => {
  it.each([
    ["Departamento", "dep-lim", "?departamento_id=dep-lim", "Jabón líquido"],
    ["Categoría", "cat-caf", "?categoria_id=cat-caf", "Café molido"],
    ["Venta", "si", "?permite_venta=true", "Café molido"],
    ["Venta", "no", "?permite_venta=false", "Jabón líquido"],
  ])("filtra por %s = %s", async (campo, valor, consulta, esperado) => {
    montar()
    await esperarCatalogos()
    await waitFor(() => expect(estado()).toBe("2 productos"))
    expect(consultas).toEqual([""])

    elegir(campo, valor)
    await waitFor(() => expect(estado()).toBe("1 producto"))
    expect(screen.getByText(esperado)).toBeDefined()
    expect(consultas).toEqual(["", consulta])
  })
})

describe("búsqueda y paginación", () => {
  const muchos = Array.from({ length: 45 }, (_, i) => {
    const numero = String(i + 1).padStart(6, "0")
    return producto({ id: `p-${numero}`, sku: `BEB-${numero}`, nombre: `Té ${numero}` })
  })

  it("busca por nombre y por SKU sin volver a llamar a la API", async () => {
    montar()
    await screen.findByText("Café molido")
    buscar("jabon")
    expect(estado()).toBe("1 producto")
    expect(screen.queryByText("Café molido")).toBeNull()
    buscar("beb-000001")
    expect(screen.getByText("Café molido")).toBeDefined()
    expect(screen.queryByText("Jabón líquido")).toBeNull()
    expect(consultas).toEqual([""])
  })

  it("pagina de a 20 y desactiva los botones en los extremos", async () => {
    servirProductos(muchos)
    montar()
    await screen.findByText("Página 1 de 3")
    const boton = (name: string) =>
      screen.getByRole<HTMLButtonElement>("button", { name })
    expect(screen.getAllByRole("listitem")).toHaveLength(20)
    expect(boton("Anterior").disabled).toBe(true)

    fireEvent.click(boton("Siguiente"))
    fireEvent.click(boton("Siguiente"))
    expect(screen.getByText("Página 3 de 3")).toBeDefined()
    expect(screen.getAllByRole("listitem")).toHaveLength(5)
    expect(boton("Siguiente").disabled).toBe(true)

    fireEvent.click(boton("Anterior"))
    expect(screen.getByText("Página 2 de 3")).toBeDefined()
  })

  it("vuelve a la página 1 al buscar y al filtrar", async () => {
    servirProductos(muchos)
    montar()
    await screen.findByText("Página 1 de 3")
    fireEvent.click(screen.getByRole("button", { name: "Siguiente" }))
    buscar("té")
    expect(screen.getByText("Página 1 de 3")).toBeDefined()

    fireEvent.click(screen.getByRole("button", { name: "Siguiente" }))
    elegir("Venta", "si")
    expect(await screen.findByText("Página 1 de 3")).toBeDefined()
  })
})

describe("version", () => {
  it("al cambiar pide de nuevo los productos y conserva filtros, búsqueda y página", async () => {
    let nombre = "Té"
    const pedidos: string[] = []
    servidor.use(
      http.get(`${urlBase}/api/productos`, ({ request }) => {
        pedidos.push(new URL(request.url).search)
        return responder(
          Array.from({ length: 45 }, (_, i) =>
            producto({ id: `p-${i}`, nombre: `${nombre} ${i}` }),
          ),
        )
      }),
    )
    const vista = (version: number) => (
      <ListadoProductos urlBase={urlBase} permisos={[]} version={version} />
    )
    const { rerender } = render(vista(1))
    await screen.findByText("Página 1 de 3")
    elegir("Venta", "si")
    await screen.findByText("Página 1 de 3")
    buscar("té")
    fireEvent.click(screen.getByRole("button", { name: "Siguiente" }))
    llevarVista.mockClear()
    expect(pedidos).toEqual(["", "?permite_venta=true"])

    nombre = "Té nuevo"
    rerender(vista(2))
    expect(await screen.findByText("Té nuevo 20")).toBeDefined()
    expect(pedidos).toEqual(["", "?permite_venta=true", "?permite_venta=true"])
    expect(screen.getByText("Página 2 de 3")).toBeDefined()
    expect(screen.getByLabelText<HTMLSelectElement>("Venta").value).toBe("si")
    expect(screen.getByLabelText<HTMLInputElement>("Buscar por nombre o SKU").value).toBe(
      "té",
    )
    // Refrescar no mueve la vista ni el foco.
    expect(llevarVista).not.toHaveBeenCalled()
  })
})

describe("vista y foco al cambiar de página", () => {
  const muchos = Array.from({ length: 45 }, (_, i) =>
    producto({ id: `p-${i}`, nombre: `Té ${i}` }),
  )
  const clic = (name: string) => {
    const boton = screen.getByRole("button", { name })
    boton.focus()
    fireEvent.click(boton)
  }

  it.each([
    ["Siguiente", ["Siguiente"], 2],
    ["Anterior", ["Siguiente", "Siguiente", "Anterior"], 2],
  ])("%s los lleva al inicio de los resultados", async (_nombre, clics, pagina) => {
    servirProductos(muchos)
    montar()
    await screen.findByText("Página 1 de 3")
    clics.forEach(clic)

    const lista = screen.getByRole("list", { name: `Resultados, página ${pagina} de 3` })
    expect(document.activeElement).toBe(lista)
    expect(llevarVista).toHaveBeenCalledTimes(clics.length)
    expect(llevarVista.mock.contexts.at(-1)).toBe(lista)
  })

  it("no los mueve en la primera carga, al buscar ni al filtrar", async () => {
    servirProductos(muchos)
    montar()
    await screen.findByText("Página 1 de 3")
    expect(document.activeElement).toBe(document.body)
    expect(llevarVista).not.toHaveBeenCalled()

    // Desde la página 2, buscar y filtrar vuelven a la 1 sin mover el foco.
    clic("Siguiente")
    llevarVista.mockClear()
    const campo = screen.getByLabelText("Buscar por nombre o SKU")
    campo.focus()
    buscar("té")
    expect(screen.getByText("Página 1 de 3")).toBeDefined()
    expect(document.activeElement).toBe(campo)
    expect(llevarVista).not.toHaveBeenCalled()

    clic("Siguiente")
    llevarVista.mockClear()
    const venta = screen.getByLabelText("Venta")
    venta.focus()
    elegir("Venta", "si")
    expect(await screen.findByText("Página 1 de 3")).toBeDefined()
    expect(document.activeElement).toBe(venta)
    expect(llevarVista).not.toHaveBeenCalled()
  })
})

describe("estados", () => {
  it("avisa que está cargando", async () => {
    montar()
    expect(estado()).toBe("Cargando productos…")
    await waitFor(() => expect(estado()).toBe("2 productos"))
  })

  it("distingue «sin productos» de «sin resultados»", async () => {
    servirProductos([])
    montar()
    await waitFor(() => expect(estado()).toBe("Sin productos."))
    buscar("algo")
    expect(estado()).toBe("Sin resultados.")
    buscar("")
    elegir("Venta", "si")
    await waitFor(() => expect(estado()).toBe("Sin resultados."))
  })

  it("si fallan los productos muestra el error y permite reintentar", async () => {
    servidor.use(http.get(`${urlBase}/api/productos`, fallar, { once: true }))
    montar()
    const alerta = await screen.findByRole("alert")
    expect(alerta.textContent).toContain("No se pudieron cargar los productos.")
    expect(screen.queryAllByRole("listitem")).toHaveLength(0)

    fireEvent.click(within(alerta).getByRole("button", { name: "Reintentar" }))
    expect(await screen.findByText("Café molido")).toBeDefined()
    expect(screen.queryByRole("alert")).toBeNull()
  })

  it("si falla todo muestra un solo error y el reintento repite todo", async () => {
    servidor.use(
      ...["productos", "departamentos", "categorias"].map((ruta) =>
        http.get(`${urlBase}/api/${ruta}`, fallar, { once: true }),
      ),
    )
    montar()
    await screen.findByText("No se pudieron cargar los productos.")
    fireEvent.click(screen.getByRole("button", { name: "Reintentar" }))
    await esperarCatalogos()
    expect(await screen.findByText("Café molido")).toBeDefined()
    expect(screen.queryByRole("alert")).toBeNull()
  })

  it.each([
    ["departamentos", "Filtros no disponibles: departamento.", "Departamento"],
    ["categorias", "Filtros no disponibles: categoría.", "Categoría"],
  ])(
    "si falla %s muestra igual los productos y permite reintentar",
    async (ruta, mensaje, campo) => {
      servidor.use(http.get(`${urlBase}/api/${ruta}`, fallar, { once: true }))
      montar()
      expect(await screen.findByText(mensaje)).toBeDefined()
      expect(await screen.findByText("Café molido")).toBeDefined()
      expect(screen.getAllByText(/No disponible$/)).toHaveLength(2)
      expect(screen.getByLabelText<HTMLSelectElement>(campo).disabled).toBe(true)

      fireEvent.click(screen.getByRole("button", { name: "Reintentar" }))
      await esperarCatalogos()
      expect(screen.queryByRole("alert")).toBeNull()
      // Los productos ya estaban bien: no se vuelven a pedir.
      expect(consultas).toEqual([""])
    },
  )
})

describe("filtros que cambian rápido", () => {
  // «A la venta» queda esperando hasta que la prueba la libera.
  function prepararLenta(responderLenta: () => Response) {
    let liberar = () => {}
    const espera = new Promise<void>((resolver) => {
      liberar = resolver
    })
    let pedida = false
    let respondida = false
    servidor.use(
      http.get(`${urlBase}/api/productos`, async ({ request }) => {
        const venta = new URL(request.url).searchParams.get("permite_venta")
        if (venta !== "true")
          return responder(venta === "false" ? [jabon] : [cafe, jabon])
        pedida = true
        await espera
        respondida = true
        return responderLenta()
      }),
    )
    return {
      liberar: () => liberar(),
      pedida: () => pedida,
      respondida: () => respondida,
    }
  }

  it.each([
    ["una respuesta atrasada", () => responder([cafe])],
    ["un error atrasado", fallar],
  ])("ignora %s de un filtro anterior", async (_caso, responderLenta) => {
    const lenta = prepararLenta(responderLenta)
    montar()
    await waitFor(() => expect(estado()).toBe("2 productos"))

    elegir("Venta", "si")
    await waitFor(() => expect(lenta.pedida()).toBe(true))
    elegir("Venta", "no")
    await waitFor(() => expect(estado()).toBe("1 producto"))

    lenta.liberar()
    await waitFor(() => expect(lenta.respondida()).toBe(true))
    await delay(50)
    expect(screen.getByText("Jabón líquido")).toBeDefined()
    expect(screen.queryByText("Café molido")).toBeNull()
    expect(screen.queryByRole("alert")).toBeNull()
  })

  it("una petición cancelada no muestra error ni «Reintentar»", async () => {
    const senales: AbortSignal[] = []
    servidor.use(
      http.get(`${urlBase}/api/productos`, async ({ request }) => {
        senales.push(request.signal)
        await delay("infinite")
      }),
    )
    montar()
    await waitFor(() => expect(senales).toHaveLength(1))
    elegir("Venta", "si")
    await waitFor(() => expect(senales).toHaveLength(2))
    await delay(50)

    // La primera se canceló de verdad y la segunda sigue pendiente.
    expect(senales.map((s) => s.aborted)).toEqual([true, false])
    expect(estado()).toBe("Cargando productos…")
    expect(screen.queryByRole("alert")).toBeNull()
    expect(screen.queryByRole("button", { name: "Reintentar" })).toBeNull()
  })
})

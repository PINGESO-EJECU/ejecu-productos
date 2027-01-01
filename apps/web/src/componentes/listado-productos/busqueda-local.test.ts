import { describe, expect, it } from "vitest"
import { productosIniciales } from "../../mocks/datos.ts"
import { buscarProductos, paginar } from "./busqueda-local.ts"

const base = productosIniciales[0]!
const productos = [
  { ...base, nombre: "Café molido", sku: "BEB-000001" },
  { ...base, nombre: "Jabón líquido", sku: "LIM-000001" },
]
const nombres = (texto: string) => buscarProductos(productos, texto).map((p) => p.nombre)

describe("buscarProductos", () => {
  it("busca por nombre sin distinguir mayúsculas ni tildes", () => {
    expect(nombres("CAFE")).toEqual(["Café molido"])
    expect(nombres(" jabón ")).toEqual(["Jabón líquido"])
  })

  it("busca por SKU", () => {
    expect(nombres("lim-0")).toEqual(["Jabón líquido"])
  })

  it("sin texto devuelve todos", () => {
    expect(nombres("  ")).toHaveLength(2)
  })
})

describe("paginar", () => {
  const numeros = Array.from({ length: 41 }, (_, i) => i + 1)

  it("corta de a 20 y deja el resto en la última página", () => {
    expect(paginar(numeros, 1).elementos).toEqual(numeros.slice(0, 20))
    expect(paginar(numeros, 3)).toEqual({ elementos: [41], pagina: 3, totalPaginas: 3 })
  })

  it("20 elementos exactos caben en una página", () => {
    expect(paginar(numeros.slice(0, 20), 1).totalPaginas).toBe(1)
  })

  it("lleva una página inexistente a la más cercana", () => {
    expect(paginar(numeros, 9).pagina).toBe(3)
    expect(paginar(numeros, 0).pagina).toBe(1)
    expect(paginar([], 1)).toEqual({ elementos: [], pagina: 1, totalPaginas: 1 })
  })
})

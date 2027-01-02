import { describe, expect, it } from "vitest"
import type { Producto } from "../../api/tipos.ts"
import {
  CAMPOS,
  cuerpoActualizar,
  cuerpoCrear,
  repartirErrores,
  validar,
  valoresDe,
  valoresTrasGuardar,
  type Valores,
} from "./datos-formulario.ts"

const cafe: Producto = {
  id: "p-1",
  sku: "BEB-000001",
  departamento_id: "dep-beb",
  nombre: "Café molido",
  descripcion: "Tostado",
  imagen_url: null,
  imagen_alt: null,
  categoria_ids: ["cat-caf", "cat-hog"],
  costo_unitario: 9990,
  precio_venta: 15990,
  tipo_impuesto: "IVA",
  permite_venta: true,
  activo: true,
  creado_en: "2026-11-19T12:00:00Z",
  actualizado_en: "2026-11-19T12:00:00Z",
}
const sinPrecio: Producto = { ...cafe, precio_venta: null, permite_venta: false }
const con = (cambios: Partial<Valores>, base = cafe) => ({
  ...valoresDe(base),
  ...cambios,
})

describe("validar", () => {
  it("acepta un producto correcto", () => {
    expect(validar(valoresDe(cafe))).toEqual({})
  })

  it("al crear marca cada campo obligatorio, sin exigir el precio", () => {
    expect(Object.keys(validar(valoresDe())).sort()).toEqual([
      "categoria_ids",
      "costo_unitario",
      "departamento_id",
      "nombre",
      "tipo_impuesto",
    ])
  })

  it.each<[string, Partial<Valores>]>([
    ["nombre", { nombre: "   " }],
    ["nombre", { nombre: "a".repeat(201) }],
    ["descripcion", { descripcion: "a".repeat(1001) }],
    ["costo_unitario", { costo_unitario: "-1" }],
    ["costo_unitario", { costo_unitario: "12.990" }],
    ["costo_unitario", { costo_unitario: "99999999999999999999" }],
    ["precio_venta", { precio_venta: "1e3" }],
  ])("rechaza %s con %j", (campo, cambios) => {
    expect(Object.keys(validar(con(cambios)))).toEqual([campo])
  })

  it.each([
    ["a la venta y vacío", true, "", "escribe un precio"],
    ["a la venta y en cero", true, "0", "mayor que cero"],
    ["fuera de venta y vacío", false, "", undefined],
    ["fuera de venta y en cero", false, "0", undefined],
  ])("precio %s", (_caso, permite_venta, precio_venta, mensaje) => {
    const { precio_venta: error } = validar(
      con({ permite_venta, precio_venta }, sinPrecio),
      sinPrecio,
    )
    if (mensaje) expect(error).toContain(mensaje)
    else expect(error).toBeUndefined()
  })

  it("no deja borrar un precio que ya existía, aunque no esté a la venta", () => {
    const valores = con({ permite_venta: false, precio_venta: "" })
    expect(validar(valores, cafe).precio_venta).toContain("no se puede borrar")
  })
})

describe("lo que se envía", () => {
  it("al crear omite la descripción y el precio vacíos", () => {
    const cuerpo = cuerpoCrear(
      con({ nombre: " Té ", descripcion: "", precio_venta: "", permite_venta: false }),
    )
    expect(JSON.parse(JSON.stringify(cuerpo))).toEqual({
      departamento_id: "dep-beb",
      nombre: "Té",
      categoria_ids: ["cat-caf", "cat-hog"],
      costo_unitario: 9990,
      tipo_impuesto: "IVA",
      permite_venta: false,
    })
  })

  it.each<[string, Partial<Valores>, object]>([
    ["nada", {}, {}],
    ["espacios de más", { nombre: " Café molido " }, {}],
    ["otro orden de categorías", { categoria_ids: ["cat-hog", "cat-caf"] }, {}],
    ["el precio", { precio_venta: "20000" }, { precio_venta: 20000 }],
    ["la descripción borrada", { descripcion: "" }, { descripcion: "" }],
    ["categorías", { categoria_ids: ["cat-hog"] }, { categoria_ids: ["cat-hog"] }],
  ])("al editar %s", (_caso, cambios, esperado) => {
    expect(cuerpoActualizar(con(cambios), cafe)).toEqual(esperado)
  })
})

describe("valoresTrasGuardar", () => {
  it("usa la respuesta y conserva lo que se siguió escribiendo", () => {
    const enviados = con({ nombre: "Café nuevo" })
    const actuales = { ...enviados, descripcion: "Escrito mientras guardaba" }
    const guardado = { ...cafe, nombre: "Café nuevo", costo_unitario: 500 }
    expect(valoresTrasGuardar(enviados, actuales, guardado)).toEqual({
      ...valoresDe(guardado),
      descripcion: "Escrito mientras guardaba",
    })
  })
})

describe("repartirErrores", () => {
  const repartir = (errors: { location?: string; message?: string }[] | null) =>
    repartirErrores(
      { detail: "Detalle general.", errors },
      ["cat-caf", "cat-borrada"],
      [{ id: "cat-caf", nombre: "Cafetería" }],
      CAMPOS,
    )

  it("une los errores de un campo y nombra la categoría por su posición", () => {
    expect(
      repartir([
        { location: "body.nombre", message: "Uno." },
        { location: "body.nombre", message: "Dos." },
        { location: "body.categoria_ids[0]", message: "No existe." },
        { location: "body.categoria_ids[1]", message: "Tampoco." },
      ]),
    ).toEqual({
      porCampo: {
        nombre: "Uno. Dos.",
        categoria_ids: "Cafetería: No existe. Tampoco.",
      },
      generales: [],
    })
  })

  it("lo que no calza con un campo queda como general", () => {
    expect(
      repartir([
        { location: "body", message: "Falta algo." },
        { location: "body.sku", message: "No se acepta." },
        {},
      ]),
    ).toEqual({
      porCampo: {},
      generales: ["Falta algo.", "No se acepta.", "Detalle general."],
    })
  })

  it("sin lista de errores usa el detalle", () => {
    expect(repartir(null).generales).toEqual(["Detalle general."])
  })
})

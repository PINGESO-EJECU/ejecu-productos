import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest"
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react"
import { setupServer } from "msw/node"
import { App } from "./app.tsx"
import { departamentos } from "./mocks/datos.ts"
import { handlers } from "./mocks/handlers.ts"

const servidor = setupServer(...handlers)

beforeAll(() => servidor.listen({ onUnhandledRequest: "error" }))
afterEach(cleanup)
afterAll(() => servidor.close())

describe("App", () => {
  it("muestra el título y monta el listado de productos con los mocks", async () => {
    render(<App />)
    const titulo = screen.getByRole("heading", { level: 1 })
    expect(titulo.textContent).toContain("Productos")
    expect(await screen.findByText("Catan")).toBeDefined()
  })

  it("muestra el costo solo al ver como administrador", async () => {
    render(<App />)
    await screen.findByText("Catan")
    expect(screen.queryByText(/^Costo:/)).toBeNull()

    fireEvent.click(screen.getByLabelText("Ver como administrador"))
    expect(screen.getAllByText(/^Costo:/)).toHaveLength(4)
  })

  it("sin permiso, el formulario muestra el aviso", async () => {
    render(<App />)
    fireEvent.click(screen.getByRole("button", { name: "Nuevo producto" }))
    expect(screen.getByRole("note").textContent).toContain("productos:administrar")
  })

  it("edita el producto elegido y refresca el listado al guardar", async () => {
    render(<App />)
    fireEvent.click(screen.getByLabelText("Ver como administrador"))
    fireEvent.click(await screen.findByRole("button", { name: "Catan" }))
    expect(document.activeElement).toBe(
      screen.getByRole("region", { name: "Formulario de producto" }),
    )

    await screen.findByLabelText("Estrategia")
    fireEvent.change(screen.getByLabelText("Nombre"), { target: { value: "Catan XL" } })
    fireEvent.click(screen.getByRole("button", { name: "Guardar" }))
    expect(await screen.findByRole("button", { name: "Catan XL" })).toBeDefined()

    fireEvent.click(screen.getByRole("button", { name: "Cancelar" }))
    expect(screen.queryByRole("form")).toBeNull()
  })

  it("crea un producto y aparece en el listado", async () => {
    render(<App />)
    fireEvent.click(screen.getByLabelText("Ver como administrador"))
    fireEvent.click(screen.getByRole("button", { name: "Nuevo producto" }))
    fireEvent.click(await screen.findByLabelText("Familiar"))

    const escribir = (campo: string | RegExp, value: string) =>
      fireEvent.change(within(screen.getByRole("form")).getByLabelText(campo), {
        target: { value },
      })
    escribir("Departamento", departamentos[0]!.id)
    escribir("Nombre", "Carcassonne")
    escribir(/^Costo unitario/, "20000")
    escribir("Impuesto", "IVA")
    fireEvent.click(screen.getByRole("button", { name: "Guardar" }))
    expect(await screen.findByRole("button", { name: "Carcassonne" })).toBeDefined()
  })
})

import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest"
import { cleanup, fireEvent, render, screen } from "@testing-library/react"
import { setupServer } from "msw/node"
import { App } from "./app.tsx"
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
})

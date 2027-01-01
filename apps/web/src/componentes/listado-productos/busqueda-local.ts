// Búsqueda y paginación en el navegador, porque la API todavía no las ofrece.
// Cuando las ofrezca, este archivo se borra y el hook las pide por la API.
import type { Producto } from "../../api/tipos.ts"

export const PRODUCTOS_POR_PAGINA = 20

// Minúsculas y sin tildes, para que "cafe" encuentre "Café".
function normalizar(texto: string) {
  return texto
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase()
    .trim()
}

export function buscarProductos(productos: Producto[], texto: string) {
  const buscado = normalizar(texto)
  return productos.filter(
    (p) => normalizar(p.nombre).includes(buscado) || normalizar(p.sku).includes(buscado),
  )
}

// Si la página pedida no existe, devuelve la más cercana.
export function paginar<T>(elementos: T[], paginaPedida: number) {
  const totalPaginas = Math.max(1, Math.ceil(elementos.length / PRODUCTOS_POR_PAGINA))
  const pagina = Math.min(Math.max(1, paginaPedida), totalPaginas)
  const inicio = (pagina - 1) * PRODUCTOS_POR_PAGINA
  return {
    elementos: elementos.slice(inicio, inicio + PRODUCTOS_POR_PAGINA),
    pagina,
    totalPaginas,
  }
}

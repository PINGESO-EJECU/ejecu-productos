import { defineConfig } from "vitest/config"
import react from "@vitejs/plugin-react"
import tailwindcss from "@tailwindcss/vite"

// App de desarrollo local de los microcomponentes de Productos.
// En dev las llamadas a /api las responde MSW (src/mocks), no la API real.
// En modo "real" (pnpm web:dev:real) no hay mocks y /api va a la API local.
// DEV_TOKEN es opcional y se pasa por la terminal, nunca en un archivo:
//   DEV_TOKEN="$(curl -s 'http://127.0.0.1:8013/dev/token?perfil=admin')" pnpm web:dev:real
// Lo agrega el proxy, en Node, así que no llega al navegador. No lleva el prefijo
// VITE_ porque Vite publica esas variables en el código del front. Quien abra la
// app escribe con ese permiso: no la expongas fuera de 127.0.0.1.
const tokenDev = process.env.DEV_TOKEN
const proxyReal = {
  "/api": {
    target: "http://localhost:8011",
    headers: tokenDev ? { Authorization: `Bearer ${tokenDev}` } : undefined,
  },
}

export default defineConfig(({ mode }) => ({
  plugins: [react(), tailwindcss()],
  server: {
    // TODO: usar 51N0 cuando el documento de componentes nos asigne el número N.
    port: 5173,
    strictPort: true,
    proxy: mode === "real" ? proxyReal : undefined,
  },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    coverage: {
      provider: "v8",
      reporter: ["text", "lcov"],
      reportsDirectory: "coverage",
      include: ["src/**/*.{ts,tsx}"],
      // Lo generado, el entrypoint y el arranque del worker de MSW no son código
      // propio que tenga sentido medir.
      exclude: [
        "src/api/**",
        "src/main.tsx",
        "src/mocks/navegador.ts",
        "src/**/*.test.{ts,tsx}",
      ],
    },
  },
}))

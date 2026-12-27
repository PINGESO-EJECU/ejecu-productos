# ejecu-productos

Grupo 3 pingeso

Microservicio de productos del curso DAS. Implementa el Hito 2: contrato
publicado, lógica real en `service`, persistencia PostgreSQL con `goose`,
imagen principal de producto, configuración, observabilidad y CI.

## Estado actual

- CRUD de productos con persistencia real en PostgreSQL (`pgxpool`) y
  migraciones `goose` (`00001`, `00002`, `00003` y `00004`).
- SKU autogenerado e inmutable por departamento (`BEB-000001`): el cliente no lo
  envía y no se puede cambiar.
- `costo_unitario` y `precio_venta` `int64` en pesos con IVA incluido, y
  `tipo_impuesto` (`IVA` o `EXENTO`).
- Categorización múltiple con `categoria_ids []string` y flag `permite_venta`.
- Imagen principal por producto: subida multipart, reemplazo, descarga con
  `ETag`/`304` y eliminación; metadata en PostgreSQL y bytes en `IMAGENES_DIR`.
- `config.Cargar()` fail-fast, logs JSON con `X-Request-Id`, `/healthz` y
  `/readyz`, y errores RFC 9457.
- Contrato OpenAPI generado desde los structs de Huma y validado con `oasdiff`.
- Levanta con `docker compose --profile dev up -d --build` (PostgreSQL + `migrate` + API + `identidad-dev`).
- Autenticación JWT contra el JWKS de Identidad (`AUTH_JWKS_URL`), con cookie
  `sesion` o `Authorization: Bearer`. Los `GET` de productos, catálogos e
  imágenes son públicos para invitados; las escrituras exigen
  `productos:administrar`.
- Tests unitarios y fakes SQL; el e2e contra PostgreSQL real (Testcontainers,
  golden y concurrencia) está en curso en otra rama.

## Pipeline de CI

El workflow [`.github/workflows/ci.yml`](.github/workflows/ci.yml) corre en cada
PR y en cada push a `main`. Los tres jobs son checks requeridos en `main`.

| Job | Controles |
|---|---|
| `calidad` | `go mod verify`, vet y build, contrato al día, cobertura y SonarCloud con Quality Gate |
| `seguridad` | gitleaks, govulncheck, pnpm audit, hadolint y Trivy fs |
| `imagen` | build de la imagen, Trivy image y Dockle |

- Ejecuciones del pipeline:
  [GitHub Actions](https://github.com/PINGESO-EJECU/ejecu-productos/actions/workflows/ci.yml)
- Análisis de código:
  [SonarCloud](https://sonarcloud.io/dashboard?id=emiliopobleteleiva_ejecu-productos)

## Ramas y commits

`main` está protegida: todo entra por PR, con una aprobación y los checks
`calidad`, `seguridad` e `imagen` en verde.

| Prefijo | Uso |
|---|---|
| `feat/<tema>` | funcionalidad nueva |
| `fix/<tema>` | corrección de un defecto |
| `chore/<tema>` | tooling, pipeline, dependencias y configuración |
| `docs/<tema>` | solo documentación |

Los commits siguen Conventional Commits (`feat:`, `fix:`, `chore:`, `docs:`, `ci:`).
`chore/` y `docs/` se agregan a los prefijos del DAS (§9) para el trabajo que no
cambia el comportamiento del servicio.

## Estructura

```text
apps/api/
├── cmd/api/                  # arranque del servidor
├── cmd/codegen/              # genera contracts/openapi.yaml
├── cmd/identidad-dev/        # emisor JWT/JWKS solo para desarrollo
├── cmd/migrate/              # aplica migraciones goose
├── db/migrations/            # esquema, catálogo inicial e imágenes
├── internal/api/             # structs Huma, handlers, middleware, auth y salud
├── internal/autenticacion/   # validación JWT contra JWKS + emisor de prueba
├── internal/config/          # configuración fail-fast
├── internal/sesion/          # token desde cookie/Bearer y credenciales en contexto
├── internal/service/         # reglas de negocio y validación de imágenes
├── internal/store/           # PostgreSQL, almacén de imágenes y fakes de tests
└── go.mod
contracts/openapi.yaml        # generado, no editar a mano
docker-compose.yaml           # postgres + migrate + backend para desarrollo
lefthook.yml                  # hooks de pre-commit y pre-push
docs/modos-de-falla.md
docs/decisiones.md
docs/arquitectura.md
docs/como-consumir-el-contrato.md
docs/entorno.md
docs/requerimientos-productos.md
```

## Requisitos

Las instrucciones completas para CachyOS/Arch y Ubuntu/Debian están en
[`docs/entorno.md`](docs/entorno.md).

Resumen:

- Go 1.26.0 + toolchain go1.26.12.
- Node 22.22.0 y pnpm 10.13.1, solo para el flujo del DAS.
- Docker y Docker Compose para el Hito 2.
- `go install` deja los binarios en `$HOME/go/bin`; ese directorio debe estar
  en el `PATH`. En fish:

  ```fish
  fish_add_path "$HOME/go/bin"
  fish_add_path "$HOME/.local/bin"
  exec fish
  ```

- Dockle se usa como imagen: `goodwithtech/dockle:v0.4.15` (el tag lleva `v`).

## Endpoints

| Método | Ruta | Operación |
|---|---|---|
| `GET` | `/api/departamentos` | Catálogo de departamentos (`id`, `codigo`, `nombre`) |
| `POST` | `/api/departamentos` | Crear departamento (`codigo` prefijo del SKU, inmutable) |
| `GET` | `/api/departamentos/{id}` | Obtener departamento por UUID |
| `PATCH` | `/api/departamentos/{id}` | Cambiar el nombre del departamento |
| `DELETE` | `/api/departamentos/{id}` | Eliminar departamento sin productos |
| `GET` | `/api/categorias` | Catálogo de categorías (`id`, `nombre`) |
| `POST` | `/api/categorias` | Crear categoría |
| `GET` | `/api/categorias/{id}` | Obtener categoría por UUID |
| `PATCH` | `/api/categorias/{id}` | Cambiar el nombre de la categoría |
| `DELETE` | `/api/categorias/{id}` | Eliminar categoría sin productos |
| `POST` | `/api/productos` | Crear producto |
| `GET` | `/api/productos` | Listar productos con filtros `categoria_id`, `departamento_id` y `permite_venta` |
| `GET` | `/api/productos/{id}` | Obtener producto por UUID |
| `PATCH` | `/api/productos/{id}` | Actualizar parcialmente |
| `DELETE` | `/api/productos/{id}` | Desactivar (baja lógica) |
| `POST` | `/api/productos/{id}/imagen` | Subir o reemplazar la imagen principal (multipart, JPG/PNG hasta 5 MB) |
| `GET` | `/api/productos/{id}/imagen` | Obtener la imagen principal (`?v=<hash>` para caché) |
| `DELETE` | `/api/productos/{id}/imagen` | Eliminar la imagen principal |

Los `GET` son públicos para que un invitado pueda ver productos, catálogos e
imágenes. Las escrituras (`POST`/`PATCH`/`DELETE` de productos, imágenes,
departamentos y categorías) exigen JWT válido con permiso
`productos:administrar`; el token se lee de la cookie `sesion` o de
`Authorization: Bearer`.

En `API_ENV=dev` la documentación interactiva está en `/api/docs` y el
contrato en `/api/openapi.json`.

## Para otros grupos

Si dependes de este servicio no necesitas leer el código: copia
`contracts/openapi.yaml` a `contracts/externos/productos.yaml` y genera tu
cliente desde ahí (Go con `oapi-codegen`, front con `openapi-typescript`). La
guía completa —comandos, mocks con Prism, errores y política de versionado— está
en [`docs/como-consumir-el-contrato.md`](docs/como-consumir-el-contrato.md).

## Cómo levantar la API

Desde `apps/api`:

```bash
go mod tidy
go run ./cmd/api
```

Variables opcionales para desarrollo:

```bash
API_PORT=8080
API_ENV=dev
PUBLIC_BASE_URL=http://localhost:5131
IMAGENES_DIR=./datos/imagenes
AUTH_JWKS_URL=http://localhost:8090/.well-known/jwks.json
AUTH_ISSUER=http://identidad-dev
AUTH_AUDIENCE=productos
```

Las imágenes de producto se guardan en `IMAGENES_DIR` (por defecto
`./datos/imagenes`) y su metadata en la tabla `producto_imagenes`. En Compose el
volumen `imagenes-datos` se monta en `/data/imagenes`.

`PUBLIC_BASE_URL` define el origen de `imagen_url`. En el ensamblaje debe ser el
origen público del gateway (por ejemplo `https://api.ejecu.cl`) y **no debe
cambiar el prefijo `/api/productos`**: las URLs se arman como
`<PUBLIC_BASE_URL>/api/productos/<id>/imagen?v=<hash>`. El `GET` de la imagen es
público; cuando entre auth, `POST` y `DELETE` pedirán `productos:administrar`.

Probar:

```bash
curl -s http://localhost:8080/api/productos | jq
curl -s http://localhost:8080/api/docs -o /dev/null -w '%{http_code}\n'
```

## Cómo levantar todo con Docker Compose

El flujo local usa el perfil `dev` para levantar también `identidad-dev` (el
emisor JWT/JWKS de desarrollo). Sin `--profile dev`, `identidad-dev` no arranca
y, como el servicio falla cerrado, todas las escrituras (`POST`/`PATCH`/`DELETE`)
devuelven `401`:

```bash
cp .env.example .env        # completar POSTGRES_PASSWORD
docker compose --profile dev up -d --build
docker compose ps
```

Obtener un token de prueba para escrituras (`POST`/`PATCH`/`DELETE`):

```bash
TOKEN=$(curl -s "http://127.0.0.1:8090/dev/token?perfil=admin")
curl -i -X DELETE -H "Authorization: Bearer $TOKEN" \
  http://127.0.0.1:5131/api/productos/<uuid>
```

| Servicio | URL / rol |
|---|---|
| `migrate` | Aplica migraciones `goose` y termina antes de levantar `backend` |
| API | `http://localhost:5131/api/productos` |
| Documentación interactiva | `http://localhost:5131/api/docs` |
| PostgreSQL | `localhost:5433` |
| Imágenes | volumen `imagenes-datos` montado en `/data/imagenes` |
| `identidad-dev` | perfil `dev`: JWKS en `http://localhost:8090` y token en `/dev/token?perfil=admin` |

`docker compose down` para bajar conservando los datos; `docker compose down -v`
borra también los volúmenes de PostgreSQL e imágenes. Los puertos siguen la
convención `51N1` del DAS y se publican solo en `127.0.0.1`.

## Hooks locales

```bash
pnpm install
pnpm exec lefthook install
```

`lefthook` es una `devDependency` (2.1.10): `pnpm exec` lo resuelve desde
`node_modules`, así que no hace falta instalarlo aparte ni tenerlo en el PATH.
`.npmrc` tiene `ignore-scripts=true`, así que los hooks no se instalan solos. Sin
`pnpm exec lefthook install` no hay validación local: el `pre-commit` corre
gofmt, `go vet` y Gitleaks, y el `pre-push` corre los tests y verifica que el
contrato esté al día. Detalle y prueba de Gitleaks en
[`docs/entorno.md`](docs/entorno.md).

## Cómo generar el contrato

Desde `apps/api`:

```bash
go run ./cmd/codegen
```

El archivo se escribe en `contracts/openapi.yaml`. No se edita a mano: se
regenera desde los structs.

## Decisiones

- El modelado de categorías múltiples y las decisiones de imagen/excepciones
  están en [`docs/decisiones.md`](docs/decisiones.md).
- Los modos de falla y su verificación están en
  [`docs/modos-de-falla.md`](docs/modos-de-falla.md).
- La arquitectura y el modelo de datos actuales están en
  [`docs/arquitectura.md`](docs/arquitectura.md).
- Los requerimientos del frontend y la decisión de imagen están en
  [`docs/requerimientos-productos.md`](docs/requerimientos-productos.md).
- El entorno de desarrollo está en
  [`docs/entorno.md`](docs/entorno.md).

## Versiones fijadas

- Go: `1.26.0` + `toolchain go1.26.12`.
- Huma: `v2.34.1`.
- No se agregan dependencias fuera de la tabla del DAS.

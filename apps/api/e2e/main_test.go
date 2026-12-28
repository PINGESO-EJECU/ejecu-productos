//go:build e2e

// Package e2e prueba el binario real de la API contra PostgreSQL real.
//
// No usa mocks ni fakes: compila cmd/api y cmd/migrate, crea una base propia,
// aplica las migraciones con el migrador y levanta la API como un proceso
// aparte. Las pruebas solo hablan HTTP con ella.
//
// Uso, desde apps/api:
//
//	TEST_DATABASE_URL='postgres://usuario:clave@localhost:5433/base?sslmode=disable' \
//	  go test -tags e2e -count=1 ./e2e
//
// TEST_DATABASE_URL es una conexión con permiso para crear bases (el usuario
// del compose lo tiene). La prueba crea y borra su propia base,
// productos_e2e_<pid>: no toca la base indicada en la URL y no choca con otra
// corrida en paralelo en el mismo PostgreSQL.
//
// La API exige JWT en las escrituras: la prueba levanta un emisor de prueba
// (internal/autenticacion/emisorprueba) que sirve su JWKS, como lo haría el
// servicio de Identidad, y firma los tokens que usan los escenarios.
//
// Si E2E_COVERDIR está definida (ruta absoluta), la API compilada con -cover
// deja ahí su cobertura: se le pasa como GOCOVERDIR solo a ese proceso, porque
// go test puede reemplazar GOCOVERDIR en el entorno del binario de prueba.
package e2e

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/autenticacion/emisorprueba"
)

// baseE2E es la base que crea y borra cada corrida. Lleva el PID para que dos
// procesos de prueba simultáneos contra el mismo PostgreSQL no se pisen.
var baseE2E = "productos_e2e_" + strconv.Itoa(os.Getpid())

// urlAPI es la dirección de la API levantada por TestMain.
var urlAPI string

// urlBase es la conexión a la base de la corrida, para reiniciar datos.
var urlBase string

// Emisor y audiencia de los tokens de prueba. La API los recibe como
// AUTH_ISSUER y AUTH_AUDIENCE y rechaza tokens con otros valores.
const (
	emisorE2E    = "http://identidad-e2e"
	audienciaE2E = "productos"
)

// emisor firma los tokens de los escenarios; su JWKS lo sirve TestMain.
var emisor *emisorprueba.Emisor

func TestMain(m *testing.M) {
	os.Exit(ejecutar(m))
}

// ejecutar prepara el entorno, corre las pruebas y limpia. Devuelve el código
// de salida; los defer se ejecutan antes de os.Exit.
func ejecutar(m *testing.M) int {
	adminURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if adminURL == "" {
		fmt.Fprintln(os.Stderr, "e2e: falta TEST_DATABASE_URL (ver el comentario del paquete)")
		return 1
	}

	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancelar()

	dir, err := os.MkdirTemp("", "productos-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: no se pudo crear el directorio temporal:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()

	binAPI := filepath.Join(dir, "api")
	binMigrate := filepath.Join(dir, "migrate")
	if err := compilar(ctx, binAPI, true, "./cmd/api"); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: no compiló la API:", err)
		return 1
	}
	if err := compilar(ctx, binMigrate, false, "./cmd/migrate"); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: no compiló el migrador:", err)
		return 1
	}

	dbURL, err := crearBase(ctx, adminURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: no se pudo crear la base:", err)
		return 1
	}
	defer borrarBase(adminURL)

	if err := migrar(ctx, binMigrate, dbURL); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: fallaron las migraciones:", err)
		return 1
	}

	// Identidad de prueba: firma tokens y sirve su JWKS. La API lo consulta por
	// AUTH_JWKS_URL, igual que consultaría al servicio de Identidad real.
	emisor, err = emisorprueba.Nuevo(emisorE2E)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: no se pudo crear el emisor de prueba:", err)
		return 1
	}
	jwks := httptest.NewServer(emisor)
	defer jwks.Close()

	api, err := arrancarAPI(ctx, binAPI, configAPI{
		dbURL:       dbURL,
		jwksURL:     jwks.URL + "/.well-known/jwks.json",
		imagenesDir: filepath.Join(dir, "imagenes"),
		logs:        filepath.Join(dir, "api.log"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: la API no arrancó:", err)
		return 1
	}
	defer api.detener()

	urlAPI = api.url
	urlBase = dbURL
	codigo := m.Run()

	// La API escribe su cobertura al terminar: se detiene antes de revisarla.
	api.detener()
	revisarCobertura(api.logs)
	return codigo
}

// compilar construye un comando de apps/api. Con cobertura, mide internal/
// (igual que pnpm test:api, para que Sonar sume ambos reportes) y también el
// paquete main: si main no está instrumentado, el binario no escribe nada en
// GOCOVERDIR al terminar. Sonar ya excluye cmd/api/main.go de la cobertura.
func compilar(ctx context.Context, salida string, cobertura bool, paquete string) error {
	args := []string{"build", "-o", salida}
	if cobertura {
		args = append(args, "-cover", "-coverpkg="+paquete+",./internal/...")
	}
	args = append(args, paquete)

	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = ".." // apps/api
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// crearBase deja una base vacía llamada baseE2E y devuelve su URL.
func crearBase(ctx context.Context, adminURL string) (string, error) {
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close(context.Background()) }()

	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+baseE2E+" WITH (FORCE)"); err != nil {
		return "", err
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+baseE2E); err != nil {
		return "", err
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		return "", err
	}
	u.Path = "/" + baseE2E
	return u.String(), nil
}

// borrarBase elimina la base de la corrida. Un error aquí no cambia el resultado.
func borrarBase(adminURL string) {
	ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()

	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: no se pudo borrar la base:", err)
		return
	}
	defer func() { _ = conn.Close(context.Background()) }()

	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+baseE2E+" WITH (FORCE)"); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: no se pudo borrar la base:", err)
	}
}

// migrar corre el mismo migrador que usa docker compose, antes que la API.
func migrar(ctx context.Context, binMigrate, dbURL string) error {
	cmd := exec.CommandContext(ctx, binMigrate, "-dir", "../db/migrations", "up")
	cmd.Env = append(os.Environ(), "DATABASE_URL="+dbURL)
	salida, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n%s", err, salida)
	}
	return nil
}

// procesoAPI es la API corriendo como proceso aparte.
type procesoAPI struct {
	cmd     *exec.Cmd
	url     string
	logs    string
	termino chan struct{} // se cierra cuando el proceso termina
	unaVez  sync.Once
}

// configAPI es lo que cambia en cada corrida para levantar la API.
type configAPI struct {
	dbURL       string
	jwksURL     string
	imagenesDir string
	logs        string
}

// arrancarAPI levanta la API en un puerto libre y espera a que /readyz dé 200.
func arrancarAPI(ctx context.Context, binAPI string, c configAPI) (*procesoAPI, error) {
	puerto, err := puertoLibre()
	if err != nil {
		return nil, err
	}
	urlBaseAPI := "http://127.0.0.1:" + strconv.Itoa(puerto)

	logs, err := os.Create(c.logs)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(binAPI)
	// Los valores al final reemplazan a los heredados del entorno (por ejemplo,
	// los de un .env cargado con set -a), así la prueba no depende de ellos.
	cmd.Env = append(os.Environ(),
		"API_PORT="+strconv.Itoa(puerto),
		"API_ENV=test",
		"DATABASE_URL="+c.dbURL,
		"FRONTEND_URL=http://localhost:5130",
		"PUBLIC_BASE_URL="+urlBaseAPI,
		"IMAGENES_DIR="+c.imagenesDir,
		"AUTH_JWKS_URL="+c.jwksURL,
		"AUTH_ISSUER="+emisorE2E,
		"AUTH_AUDIENCE="+audienciaE2E,
		"TZ=UTC",
	)
	if dir := dirCobertura(); dir != "" {
		cmd.Env = append(cmd.Env, "GOCOVERDIR="+dir)
	}
	cmd.Stdout = logs
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		_ = logs.Close()
		return nil, err
	}

	api := &procesoAPI{
		cmd:     cmd,
		url:     urlBaseAPI,
		logs:    c.logs,
		termino: make(chan struct{}),
	}
	// Un solo Wait por proceso: los demás esperan a que se cierre termino.
	go func() {
		_ = cmd.Wait()
		close(api.termino)
	}()

	if err := api.esperarLista(ctx, 20*time.Second); err != nil {
		api.detener()
		contenido, _ := os.ReadFile(c.logs)
		return nil, fmt.Errorf("%w\nlogs de la API:\n%s", err, contenido)
	}
	return api, nil
}

func (a *procesoAPI) esperarLista(ctx context.Context, limite time.Duration) error {
	cliente := &http.Client{Timeout: 2 * time.Second}
	hasta := time.Now().Add(limite)
	for time.Now().Before(hasta) {
		select {
		case <-a.termino:
			// Falló al arrancar (por ejemplo, configuración inválida): no tiene
			// sentido seguir esperando.
			return errors.New("la API terminó antes de estar lista")
		default:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.url+"/readyz", nil)
		if err != nil {
			return err
		}
		resp, err := cliente.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("/readyz no respondió 200 a tiempo")
}

// detener manda SIGINT para que la API se apague ordenadamente y escriba su
// cobertura en GOCOVERDIR. Si no termina a tiempo, la mata.
func (a *procesoAPI) detener() {
	a.unaVez.Do(a.apagar)
}

func (a *procesoAPI) apagar() {
	if a.cmd.Process == nil {
		return
	}
	_ = a.cmd.Process.Signal(os.Interrupt)

	select {
	case <-a.termino:
	case <-time.After(15 * time.Second):
		_ = a.cmd.Process.Kill()
		<-a.termino
	}
}

func puertoLibre() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// reiniciarDatos deja la base como recién migrada: sin productos, solo con los
// departamentos y categorías de la migración 00002 y con los correlativos de SKU
// en cero. Así cada escenario parte del mismo estado, también con -count=N.
func reiniciarDatos(t *testing.T) {
	t.Helper()
	ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()

	conn, err := pgx.Connect(ctx, urlBase)
	if err != nil {
		t.Fatalf("no se pudo conectar para reiniciar datos: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()

	const sql = `
		TRUNCATE productos CASCADE;
		DELETE FROM departamentos WHERE id NOT IN ('` + deptoBEB + `', '` + deptoHOG + `');
		DELETE FROM categorias WHERE id NOT IN ('` + catCafeteria + `', '` + catCocina + `');
		UPDATE departamentos SET ultimo_secuencial = 0;`
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("no se pudo reiniciar datos: %v", err)
	}
}

// dirCobertura devuelve E2E_COVERDIR como ruta absoluta (creándola si falta),
// o "" si no está definida.
func dirCobertura() string {
	dir := strings.TrimSpace(os.Getenv("E2E_COVERDIR"))
	if dir == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	_ = os.MkdirAll(abs, 0o755)
	return abs
}

// revisarCobertura avisa si se pidió cobertura y la API no dejó archivos, y
// muestra el final de sus logs para ver por qué.
func revisarCobertura(archivoLogs string) {
	dir := dirCobertura()
	if dir == "" {
		return
	}
	entradas, err := os.ReadDir(dir)
	if err == nil && len(entradas) > 0 {
		return
	}
	fmt.Fprintln(os.Stderr, "e2e: la API no dejó cobertura en", dir)
	if contenido, err := os.ReadFile(archivoLogs); err == nil {
		lineas := strings.Split(strings.TrimSpace(string(contenido)), "\n")
		if len(lineas) > 15 {
			lineas = lineas[len(lineas)-15:]
		}
		fmt.Fprintln(os.Stderr, "e2e: últimas líneas de la API:\n"+strings.Join(lineas, "\n"))
	}
}

// tokenDe firma un token de una hora para un perfil de emisorprueba
// ("admin" o "sin-permisos").
func tokenDe(t *testing.T, perfil string) string {
	t.Helper()
	token, err := emisor.TokenDePerfil(perfil, audienciaE2E)
	if err != nil {
		t.Fatalf("no se pudo firmar el token de %q: %v", perfil, err)
	}
	return token
}

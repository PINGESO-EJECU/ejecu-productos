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
// del compose lo tiene). La prueba crea y borra su propia base, productos_e2e:
// no toca la base indicada en la URL.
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
)

// baseE2E es la base que crea y borra cada corrida.
const baseE2E = "productos_e2e"

// urlAPI es la dirección de la API levantada por TestMain.
var urlAPI string

// urlBase es la conexión a la base de la corrida, para reiniciar datos.
var urlBase string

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

	api, err := arrancarAPI(ctx, binAPI, dbURL, filepath.Join(dir, "api.log"))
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
	cmd    *exec.Cmd
	url    string
	logs   string
	unaVez sync.Once
}

// arrancarAPI levanta la API en un puerto libre y espera a que /readyz dé 200.
func arrancarAPI(ctx context.Context, binAPI, dbURL, archivoLogs string) (*procesoAPI, error) {
	puerto, err := puertoLibre()
	if err != nil {
		return nil, err
	}

	logs, err := os.Create(archivoLogs)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(binAPI)
	// Los valores al final reemplazan a los heredados del entorno.
	cmd.Env = append(os.Environ(),
		"API_PORT="+strconv.Itoa(puerto),
		"API_ENV=test",
		"DATABASE_URL="+dbURL,
		"FRONTEND_URL=http://localhost:5130",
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
		cmd:  cmd,
		url:  "http://127.0.0.1:" + strconv.Itoa(puerto),
		logs: archivoLogs,
	}
	if err := api.esperarLista(ctx, 20*time.Second); err != nil {
		api.detener()
		contenido, _ := os.ReadFile(archivoLogs)
		return nil, fmt.Errorf("%w\nlogs de la API:\n%s", err, contenido)
	}
	return api, nil
}

func (a *procesoAPI) esperarLista(ctx context.Context, limite time.Duration) error {
	cliente := &http.Client{Timeout: 2 * time.Second}
	hasta := time.Now().Add(limite)
	for time.Now().Before(hasta) {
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

	terminado := make(chan struct{})
	go func() {
		_ = a.cmd.Wait()
		close(terminado)
	}()
	select {
	case <-terminado:
	case <-time.After(15 * time.Second):
		_ = a.cmd.Process.Kill()
		<-terminado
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

// reiniciarDatos deja la base como recién migrada: sin productos y con los
// correlativos de SKU en cero. Así cada escenario parte del mismo estado,
// también con go test -count=N.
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

// Package config lee y valida la configuración del servicio desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	puertoPorDefecto        = "8080"
	entornoPorDefecto       = "dev"
	frontendURLPorDefecto   = "http://localhost:5130"
	publicBaseURLPorDefecto = "http://localhost:5131"
	imagenesDirPorDefecto   = "./datos/imagenes"
	tzPorDefecto            = "America/Santiago"
)

// Config agrupa la configuración validada del servicio de productos.
type Config struct {
	Puerto        string
	Entorno       string
	DatabaseURL   string
	FrontendURL   string
	PublicBaseURL string
	ImagenesDir   string
	TZ            string
	AuthJWKSURL   string
	AuthIssuer    string
	AuthAudience  string
}

// Cargar lee las variables de entorno del proceso, aplica valores por defecto
// donde corresponde y valida que todas las opciones obligatorias sean válidas.
func Cargar() (Config, error) {
	puerto, err := leerPuerto()
	if err != nil {
		return Config{}, err
	}

	entorno, err := leerEntorno()
	if err != nil {
		return Config{}, err
	}

	databaseURL, err := leerDatabaseURL()
	if err != nil {
		return Config{}, err
	}

	frontendURL, err := leerFrontendURL()
	if err != nil {
		return Config{}, err
	}

	publicBaseURL, err := leerPublicBaseURL()
	if err != nil {
		return Config{}, err
	}

	authJWKSURL, err := leerAuthJWKSURL()
	if err != nil {
		return Config{}, err
	}

	authIssuer := strings.TrimSpace(os.Getenv("AUTH_ISSUER"))
	if authIssuer == "" {
		return Config{}, errors.New("falta la variable de entorno obligatoria AUTH_ISSUER")
	}

	authAudience := strings.TrimSpace(os.Getenv("AUTH_AUDIENCE"))
	if authAudience == "" {
		return Config{}, errors.New("falta la variable de entorno obligatoria AUTH_AUDIENCE")
	}

	imagenesDir := strings.TrimSpace(os.Getenv("IMAGENES_DIR"))
	if imagenesDir == "" {
		imagenesDir = imagenesDirPorDefecto
	}

	tz := strings.TrimSpace(os.Getenv("TZ"))
	if tz == "" {
		tz = tzPorDefecto
	}

	return Config{
		Puerto:        puerto,
		Entorno:       entorno,
		DatabaseURL:   databaseURL,
		FrontendURL:   frontendURL,
		PublicBaseURL: publicBaseURL,
		ImagenesDir:   imagenesDir,
		TZ:            tz,
		AuthJWKSURL:   authJWKSURL,
		AuthIssuer:    authIssuer,
		AuthAudience:  authAudience,
	}, nil
}

func leerPuerto() (string, error) {
	puerto := strings.TrimSpace(os.Getenv("API_PORT"))
	if puerto == "" {
		return puertoPorDefecto, nil
	}

	numero, err := strconv.Atoi(puerto)
	if err != nil || numero < 1 || numero > 65535 {
		return "", fmt.Errorf("API_PORT inválido %q: debe ser un puerto entre 1 y 65535", puerto)
	}

	return puerto, nil
}

func leerEntorno() (string, error) {
	entorno := strings.TrimSpace(os.Getenv("API_ENV"))
	if entorno == "" {
		return entornoPorDefecto, nil
	}

	switch entorno {
	case "dev", "test", "prod":
		return entorno, nil
	default:
		return "", fmt.Errorf("API_ENV inválido %q: debe ser dev, test o prod", entorno)
	}
}

func leerDatabaseURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if raw == "" {
		return "", errors.New("falta la variable de entorno obligatoria DATABASE_URL")
	}

	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Host == "" {
		return "", errors.New("DATABASE_URL inválida: debe usar esquema postgres:// o postgresql:// e incluir host")
	}

	return raw, nil
}

func leerFrontendURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("FRONTEND_URL"))
	if raw == "" {
		return frontendURLPorDefecto, nil
	}

	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("FRONTEND_URL inválida %q: debe incluir esquema http/https y host", raw)
	}

	return raw, nil
}

func leerAuthJWKSURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("AUTH_JWKS_URL"))
	if raw == "" {
		return "", errors.New("falta la variable de entorno obligatoria AUTH_JWKS_URL")
	}

	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("AUTH_JWKS_URL inválida %q: debe incluir esquema http/https y host", raw)
	}

	return raw, nil
}

func leerPublicBaseURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL"))
	if raw == "" {
		return publicBaseURLPorDefecto, nil
	}

	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("PUBLIC_BASE_URL inválida %q: debe incluir esquema http/https y host", raw)
	}

	return strings.TrimRight(raw, "/"), nil
}

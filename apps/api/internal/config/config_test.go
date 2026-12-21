package config

import "testing"

func limpiarVariables(t *testing.T) {
	t.Helper()
	for _, clave := range []string{
		"API_PORT",
		"API_ENV",
		"DATABASE_URL",
		"FRONTEND_URL",
		"PUBLIC_BASE_URL",
		"IMAGENES_DIR",
		"TZ",
		"AUTH_JWKS_URL",
		"AUTH_ISSUER",
		"AUTH_AUDIENCE",
	} {
		t.Setenv(clave, "")
	}
}

func setAuthValida(t *testing.T) {
	t.Helper()
	t.Setenv("AUTH_JWKS_URL", "http://identidad.test/.well-known/jwks.json")
	t.Setenv("AUTH_ISSUER", "http://identidad.test")
	t.Setenv("AUTH_AUDIENCE", "productos")
}

func TestCargar(t *testing.T) {
	t.Run("valores por defecto con DATABASE_URL obligatoria", func(t *testing.T) {
		limpiarVariables(t)
		const dbURL = "postgres://productos:prueba@postgres:5432/productos?sslmode=disable"
		t.Setenv("DATABASE_URL", dbURL)
		setAuthValida(t)

		cfg, err := Cargar()
		if err != nil {
			t.Fatalf("esperaba carga exitosa, obtuve error: %v", err)
		}
		if cfg.Puerto != "8080" {
			t.Errorf("Puerto = %q, esperaba 8080", cfg.Puerto)
		}
		if cfg.Entorno != "dev" {
			t.Errorf("Entorno = %q, esperaba dev", cfg.Entorno)
		}
		if cfg.DatabaseURL != dbURL {
			t.Errorf("DatabaseURL = %q, esperaba %q", cfg.DatabaseURL, dbURL)
		}
		if cfg.FrontendURL != "http://localhost:5130" {
			t.Errorf("FrontendURL = %q, esperaba http://localhost:5130", cfg.FrontendURL)
		}
		if cfg.PublicBaseURL != "http://localhost:5131" {
			t.Errorf("PublicBaseURL = %q, esperaba http://localhost:5131", cfg.PublicBaseURL)
		}
		if cfg.ImagenesDir != "./datos/imagenes" {
			t.Errorf("ImagenesDir = %q, esperaba ./datos/imagenes", cfg.ImagenesDir)
		}
		if cfg.TZ != "America/Santiago" {
			t.Errorf("TZ = %q, esperaba America/Santiago", cfg.TZ)
		}
		if cfg.AuthJWKSURL != "http://identidad.test/.well-known/jwks.json" || cfg.AuthIssuer != "http://identidad.test" || cfg.AuthAudience != "productos" {
			t.Errorf("auth inesperada: %+v", cfg)
		}
	})

	t.Run("variables explícitas completas", func(t *testing.T) {
		limpiarVariables(t)
		t.Setenv("API_PORT", "9090")
		t.Setenv("API_ENV", "prod")
		t.Setenv("DATABASE_URL", "postgresql://usuario:clave@postgres:5432/productos")
		t.Setenv("FRONTEND_URL", "https://productos.ejecu.cl")
		t.Setenv("PUBLIC_BASE_URL", "https://productos.ejecu.cl/")
		t.Setenv("IMAGENES_DIR", "/data/imagenes")
		t.Setenv("TZ", "UTC")
		t.Setenv("AUTH_JWKS_URL", "https://auth.ejecu.cl/.well-known/jwks.json")
		t.Setenv("AUTH_ISSUER", "https://auth.ejecu.cl")
		t.Setenv("AUTH_AUDIENCE", "productos")

		cfg, err := Cargar()
		if err != nil {
			t.Fatalf("esperaba carga exitosa, obtuve error: %v", err)
		}
		if cfg.Puerto != "9090" || cfg.Entorno != "prod" || cfg.TZ != "UTC" {
			t.Fatalf("configuración inesperada: %+v", cfg)
		}
		if cfg.FrontendURL != "https://productos.ejecu.cl" {
			t.Errorf("FrontendURL = %q", cfg.FrontendURL)
		}
		if cfg.PublicBaseURL != "https://productos.ejecu.cl" {
			t.Errorf("PublicBaseURL = %q", cfg.PublicBaseURL)
		}
		if cfg.ImagenesDir != "/data/imagenes" {
			t.Errorf("ImagenesDir = %q", cfg.ImagenesDir)
		}
		if cfg.AuthJWKSURL != "https://auth.ejecu.cl/.well-known/jwks.json" || cfg.AuthIssuer != "https://auth.ejecu.cl" || cfg.AuthAudience != "productos" {
			t.Errorf("auth inesperada: %+v", cfg)
		}
	})

	t.Run("entornos válidos", func(t *testing.T) {
		for _, entorno := range []string{"dev", "test", "prod"} {
			limpiarVariables(t)
			t.Setenv("DATABASE_URL", "postgres://u:p@postgres:5432/db")
			setAuthValida(t)
			t.Setenv("API_ENV", entorno)

			cfg, err := Cargar()
			if err != nil {
				t.Fatalf("entorno %q debería ser válido: %v", entorno, err)
			}
			if cfg.Entorno != entorno {
				t.Errorf("Entorno = %q, esperaba %q", cfg.Entorno, entorno)
			}
		}
	})

	t.Run("errores de validación", func(t *testing.T) {
		casos := []struct {
			nombre string
			env    map[string]string
		}{
			{
				nombre: "falta DATABASE_URL",
				env:    map[string]string{},
			},
			{
				nombre: "DATABASE_URL sin esquema postgres",
				env:    map[string]string{"DATABASE_URL": "http://postgres:5432/db"},
			},
			{
				nombre: "DATABASE_URL sin host",
				env:    map[string]string{"DATABASE_URL": "postgres:///db"},
			},
			{
				nombre: "API_PORT no numérico",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "API_PORT": "abc"},
			},
			{
				nombre: "API_PORT fuera de rango",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "API_PORT": "70000"},
			},
			{
				nombre: "API_ENV inválido",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "API_ENV": "staging"},
			},
			{
				nombre: "FRONTEND_URL inválida",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "FRONTEND_URL": "no-es-url"},
			},
			{
				nombre: "PUBLIC_BASE_URL inválida",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "PUBLIC_BASE_URL": "no-es-url"},
			},
			{
				nombre: "falta AUTH_JWKS_URL",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "AUTH_JWKS_URL": ""},
			},
			{
				nombre: "AUTH_JWKS_URL inválida",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "AUTH_JWKS_URL": "no-es-url"},
			},
			{
				nombre: "falta AUTH_ISSUER",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "AUTH_ISSUER": ""},
			},
			{
				nombre: "falta AUTH_AUDIENCE",
				env:    map[string]string{"DATABASE_URL": "postgres://u:p@postgres:5432/db", "AUTH_AUDIENCE": ""},
			},
		}

		for _, tc := range casos {
			t.Run(tc.nombre, func(t *testing.T) {
				limpiarVariables(t)
				setAuthValida(t)
				for k, v := range tc.env {
					t.Setenv(k, v)
				}
				if _, err := Cargar(); err == nil {
					t.Fatalf("esperaba error para %s, obtuve nil", tc.nombre)
				}
			})
		}
	})
}

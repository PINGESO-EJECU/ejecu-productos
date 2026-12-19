package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	apiinternal "github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/api"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/autenticacion"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/config"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/service"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

var version = "dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With(
		slog.String("servicio", "productos"),
		slog.String("version", version),
	)
	slog.SetDefault(logger)

	if err := ejecutar(logger); err != nil {
		logger.Error("error fatal del servicio", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func ejecutar(logger *slog.Logger) error {
	cfg, err := config.Cargar()
	if err != nil {
		return fmt.Errorf("configuración inválida: %w", err)
	}

	ctx, detener := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer detener()

	ctxArranque, cancelarArranque := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelarArranque()

	pool, err := pgxpool.New(ctxArranque, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("error al configurar el pool de PostgreSQL: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctxArranque); err != nil {
		return fmt.Errorf("no se pudo conectar a PostgreSQL: %w", err)
	}

	almacen := store.Nuevo(pool)
	almacenImagenes, err := store.NuevoAlmacenImagenesLocal(cfg.ImagenesDir)
	if err != nil {
		return fmt.Errorf("no se pudo inicializar el almacenamiento de imágenes: %w", err)
	}
	validador, err := autenticacion.Nuevo(ctx, cfg.AuthJWKSURL, cfg.AuthIssuer, cfg.AuthAudience)
	if err != nil {
		return fmt.Errorf("configuración JWT inválida: %w", err)
	}

	servicio := service.Nuevo(almacen, almacenImagenes)
	manejadores := apiinternal.NuevosManejadoresProductosConServicio(servicio, cfg.PublicBaseURL)

	mux := http.NewServeMux()
	api := apiinternal.NuevaAPI(mux, version, cfg.Entorno)
	apiinternal.Registrar(api, manejadores, validador)

	mux.HandleFunc("GET /healthz", apiinternal.NuevoHealthz())
	mux.HandleFunc("GET /readyz", apiinternal.NuevoReadyz(pool))

	servidor := &http.Server{
		Addr:              ":" + cfg.Puerto,
		Handler:           apiinternal.NuevoMiddlewareRegistro(logger)(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	erroresServidor := make(chan error, 1)
	go func() {
		logger.Info("servicio de productos escuchando",
			slog.String("puerto", cfg.Puerto),
			slog.String("entorno", cfg.Entorno),
		)
		if err := servidor.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			erroresServidor <- err
		}
		close(erroresServidor)
	}()

	select {
	case err := <-erroresServidor:
		if err != nil {
			return fmt.Errorf("error del servidor HTTP: %w", err)
		}
	case <-ctx.Done():
	}

	ctxApagado, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	if err := servidor.Shutdown(ctxApagado); err != nil {
		return fmt.Errorf("error al apagar el servidor: %w", err)
	}

	return nil
}

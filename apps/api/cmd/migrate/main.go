// Comando migrate aplica las migraciones SQL de goose sobre PostgreSQL.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	dir := flag.String("dir", "/app/db/migrations", "directorio de migraciones SQL")
	flag.Parse()

	comando := "up"
	if flag.NArg() > 0 {
		comando = flag.Arg(0)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With(
		slog.String("servicio", "productos-migrate"),
	)

	if err := ejecutar(logger, *dir, comando); err != nil {
		logger.Error("error al ejecutar migraciones", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func ejecutar(logger *slog.Logger, dir, comando string) error {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return fmt.Errorf("falta la variable de entorno obligatoria DATABASE_URL")
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("error al abrir conexión a PostgreSQL: %w", err)
	}
	defer func() {
		_ = db.Close()
	}()

	ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("no se pudo conectar a PostgreSQL: %w", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("error al configurar dialecto de goose: %w", err)
	}

	switch comando {
	case "up":
		err = goose.UpContext(ctx, db, dir)
	case "down":
		err = goose.DownContext(ctx, db, dir)
	case "status":
		err = goose.StatusContext(ctx, db, dir)
	default:
		return fmt.Errorf("comando de migración no soportado %q (use up, down o status)", comando)
	}
	if err != nil {
		return fmt.Errorf("falló goose %s: %w", comando, err)
	}

	logger.Info("migración completada", slog.String("comando", comando), slog.String("dir", dir))
	return nil
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jeysel-dev/compras-publicas-sc/api/internal/config"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/db"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/httpapi"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/webpages"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := config.Load()

	renderer, err := webpages.New(cfg.StaticDir)
	if err != nil {
		logger.Error("falha na inicialização dos templates/manifest Vite", "erro", err)
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		logger.Error("falha ao inicializar pool PostgreSQL", "erro", err)
		os.Exit(1)
	}
	defer pool.Close()

	router := httpapi.NewRouter(pool, renderer, cfg.CacheTTL, logger)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("servidor Go iniciado", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("erro fatal no servidor HTTP", "erro", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Info("encerrando servidor HTTP (graceful shutdown)")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("erro no graceful shutdown", "erro", err)
	}
}

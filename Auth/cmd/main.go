package main

import (
	"Classroom/Auth/internal/app"
	"Classroom/Auth/internal/config"
	"Classroom/Auth/internal/controller"
	"Classroom/Auth/internal/repo"
	"Classroom/Auth/internal/service"
	"Classroom/Auth/pkg/postgres"
	"Classroom/Auth/pkg/redis"
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	conf := config.MustNew()

	postgres := postgres.MustNew(conf.PostgresURL)
	defer postgres.Close()

	redis := redis.MustNew(conf.RedisURL)
	defer redis.Close()

	userRepo := repo.NewUserRepo(postgres)
	tokenRepo := repo.NewTokenRepo(redis)
	authService := service.NewAuthService(logger, userRepo, tokenRepo, service.Config{
		JwtSecret:  conf.Auth.JwtSecret,
		AccessTTL:  conf.Auth.AccessTTL,
		RefreshTTL: conf.Auth.RefreshTTL,
	})
	authController := controller.NewAuthController(logger, authService)

	app := app.New(logger, conf, authController)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go app.Start()
	<-ctx.Done()
	app.Stop()
}

func init() {
	godotenv.Load()
}

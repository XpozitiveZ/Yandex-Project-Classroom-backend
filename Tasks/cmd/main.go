package main

import (
	"Classroom/Tasks/internal/app"
	"Classroom/Tasks/internal/config"
	"Classroom/Tasks/internal/controller"
	"Classroom/Tasks/internal/producer"
	"Classroom/Tasks/internal/repo"
	"Classroom/Tasks/internal/service"
	"Classroom/Tasks/pkg/postgres"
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

	producer := producer.MustNewProducer([]string{conf.KafkaBroker})
	defer producer.Close()

	taskRepo := repo.NewTaskRepo(postgres)
	statusesRepo := repo.NewStatusesRepo(postgres)
	taskService := service.NewTaskService(logger, taskRepo, statusesRepo, producer)
	taskController := controller.NewTaskController(logger, taskService)

	app := app.New(logger, conf, taskController)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go app.Start()
	<-ctx.Done()
	app.Stop()
}

func init() {
	godotenv.Load()
}

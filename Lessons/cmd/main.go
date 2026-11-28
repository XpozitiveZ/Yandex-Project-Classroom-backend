package main

import (
	"Classroom/Lessons/internal/app"
	"Classroom/Lessons/internal/config"
	"Classroom/Lessons/internal/controller"
	"Classroom/Lessons/internal/producer"
	"Classroom/Lessons/internal/repo"
	"Classroom/Lessons/internal/service"
	"Classroom/Lessons/pkg/postgres"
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

	lessonRepo := repo.NewLessonRepo(postgres)
	lessonService := service.NewLessonService(logger, lessonRepo, producer)
	lessonController := controller.NewLessonController(logger, lessonService)

	app := app.New(logger, conf, lessonController)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go app.Start()
	<-ctx.Done()
	app.Stop()
}

func init() {
	godotenv.Load()
}

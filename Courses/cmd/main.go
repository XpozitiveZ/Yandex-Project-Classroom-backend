package main

import (
	"Classroom/Courses/internal/app"
	"Classroom/Courses/internal/config"
	"Classroom/Courses/internal/controller"
	"Classroom/Courses/internal/producer"
	"Classroom/Courses/internal/repo"
	"Classroom/Courses/internal/service"
	"Classroom/Courses/pkg/postgres"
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

	courseRepo := repo.NewCoursesRepo(postgres)
	courseService := service.NewCoursesService(logger, courseRepo, producer)
	courseController := controller.NewCoursesController(logger, courseService)

	app := app.New(logger, conf, courseController)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go app.Start()
	<-ctx.Done()
	app.Stop()
}

func init() {
	godotenv.Load()
}

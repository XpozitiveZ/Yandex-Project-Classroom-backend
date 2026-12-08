package app

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"os"

	"Classroom/Runner/internal/controller"
	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/service"
)

func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	logger := log.New(stderr, "runner: ", log.LstdFlags)
	if len(args) == 1 && args[0] == "serve" {
		if err := controller.ServeQueue(ctx, os.Getenv("RUNNER_QUEUE_SOCKET"), logger); err != nil {
			logger.Print(err)
			return 1
		}
		return 0
	}
	progress := json.NewEncoder(stderr)
	runner := service.New(logger, func(event domain.Progress) {
		_ = progress.Encode(event)
	})
	return controller.New(runner, stdin, stdout, stderr).Run(ctx, args)
}

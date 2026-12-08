package app

import (
	"context"
	"encoding/json"
	"io"
	"log"

	"Classroom/Runner/internal/controller"
	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/service"
)

func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	logger := log.New(stderr, "runner: ", log.LstdFlags)
	progress := json.NewEncoder(stderr)
	runner := service.New(logger, func(event domain.PreparationProgress) {
		_ = progress.Encode(event)
	})
	return controller.New(runner, stdin, stdout, stderr).Run(ctx, args)
}

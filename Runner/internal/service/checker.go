package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"Classroom/Runner/internal/vm"
)

type checkGrade struct {
	Score    int
	MaxScore int
}

type checkOutcome struct {
	grade checkGrade
	err   error
}

type checkerEvent struct {
	Event    string `json:"event"`
	Number   int    `json:"number"`
	Total    int    `json:"total"`
	Score    *int   `json:"score"`
	MaxScore *int   `json:"max_score"`
}

func runChecker(ctx context.Context, pair *vm.Run, checker vm.Machine, script []byte, started func() bool, progress func(int, int)) (checkGrade, error) {
	procCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stdout, pipe := io.Pipe()
	var stderr logTail
	done := make(chan error, 1)
	go func() {
		const checkFile = checkerDir + "/check.py"
		const command = "umask 077; cat > " + checkFile + " && exec env LAB_WORKER_HOST=worker LAB_START_FILE=" + startMarker + " python3 -u " + checkFile
		err := pair.Stream(procCtx, checker, bytes.NewReader(script), pipe, &stderr, command)
		_ = pipe.Close()
		done <- err
	}()
	grade, parseErr := readChecker(stdout, started, progress)
	_ = stdout.Close()
	if parseErr != nil {
		cancel()
	}
	execErr := <-done
	if ctx.Err() != nil {
		return checkGrade{}, ctx.Err()
	}
	if parseErr != nil && errors.Is(execErr, context.Canceled) {
		execErr = nil // The parser stopped the command after a protocol error.
	}
	if err := errors.Join(parseErr, execErr); err != nil {
		return checkGrade{}, fmt.Errorf("check.py: %w\n%s", err, strings.TrimSpace(string(stderr)))
	}
	return grade, nil
}

func readChecker(input io.Reader, started func() bool, progress func(int, int)) (checkGrade, error) {
	scanner := bufio.NewScanner(input)
	var grade checkGrade
	var ready, finished bool
	var number, total int
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		if finished {
			return grade, errors.New("unexpected output after the final result")
		}
		var event checkerEvent
		if err := json.Unmarshal(line, &event); err != nil {
			return grade, fmt.Errorf("invalid JSONL event: %w", err)
		}
		switch event.Event {
		case "ready":
			if ready || !started() {
				return grade, errors.New("ready must be emitted once, after make start succeeds")
			}
			ready = true
		case "test":
			if !ready || event.Number != number+1 || event.Total < event.Number || (number != 0 && event.Total != total) {
				return grade, errors.New("test events must be consecutive and use a consistent total after ready")
			}
			number, total = event.Number, event.Total
			progress(number, total)
		case "result":
			if !ready || number == 0 || number != total || event.Score == nil || event.MaxScore == nil || *event.MaxScore <= 0 || *event.Score < 0 || *event.Score > *event.MaxScore {
				return grade, errors.New("result requires completed tests and a score within the positive maximum")
			}
			grade = checkGrade{Score: *event.Score, MaxScore: *event.MaxScore}
			finished = true
		default:
			return grade, fmt.Errorf("unknown check.py event %q", event.Event)
		}
	}
	if err := scanner.Err(); err != nil {
		return grade, err
	}
	if !finished {
		return grade, errors.New("check.py finished without a result")
	}
	return grade, nil
}

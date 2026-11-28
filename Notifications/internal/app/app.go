package app

import (
	"Classroom/Notifications/pkg/events"
	"Classroom/Notifications/pkg/logger"
	"context"
)

type Consumer interface {
	ConsumeTopic(ctx context.Context, topic string)
	Close() error
}

var topics = []string{
	events.CourseEnrolledTopic,
	events.CourseExpelledTopic,
	events.TaskCreatedTopic,
	events.LessonCreatedTopic,
}

type app struct {
	consumer Consumer
}

func New(consumer Consumer) *app {
	return &app{consumer: consumer}
}

func (a *app) Start(ctx context.Context) {
	for _, topic := range topics {
		a.consumer.ConsumeTopic(ctx, topic)
	}

	logger.Info(ctx, "notifications service started")
	<-ctx.Done()
}

func (a *app) Stop() error {
	return a.consumer.Close()
}

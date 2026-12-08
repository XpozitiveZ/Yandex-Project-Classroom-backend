FROM golang:1.24.2-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o tasks cmd/main.go
RUN mkdir /runner-queue && touch /runner-queue/.keep

FROM gcr.io/distroless/base-debian12

WORKDIR /app

COPY --from=builder /app/tasks ./tasks
COPY --from=builder --chown=65532:65532 /runner-queue /runner-queue

USER nonroot:nonroot

ENTRYPOINT ["./tasks"]

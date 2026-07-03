# Этап сборки
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Кэшируем зависимости отдельно от исходников.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Статический бинарник.
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/taskflow ./cmd/taskflow

# Финальный минимальный образ
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates

COPY --from=builder /app/taskflow ./taskflow

EXPOSE 8080

CMD ["./taskflow"]

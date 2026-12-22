FROM golang:1.26.11-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/server ./cmd/server

FROM alpine:3.21

RUN apk --no-cache add ca-certificates tzdata wget
WORKDIR /app

COPY --from=builder /out/server /app/server
COPY config ./config
COPY migrations ./migrations

EXPOSE 8000
CMD ["/app/server"]

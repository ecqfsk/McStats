FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/mcstats-api ./cmd/server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/mcstats-api /app/mcstats-api
RUN mkdir -p /app/data
ENV PORT=8090
ENV DB_PATH=/app/data/mcstats.db
EXPOSE 8090
VOLUME ["/app/data"]
ENTRYPOINT ["/app/mcstats-api"]

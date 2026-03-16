FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /ergon .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=builder /ergon /usr/local/bin/ergon

VOLUME /data
EXPOSE 8080

ENTRYPOINT ["ergon"]

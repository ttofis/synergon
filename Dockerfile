FROM golang:1.26-alpine AS builder

RUN apk add --no-cache gcc musl-dev

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /launcher .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=builder /launcher /usr/local/bin/launcher

VOLUME /data
EXPOSE 8080

ENTRYPOINT ["launcher"]

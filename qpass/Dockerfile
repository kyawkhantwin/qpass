FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/qms-api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/qms-migrate ./cmd/migrate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/qms-seed ./cmd/seed

FROM alpine:3.22

ARG APP_VERSION=2.0.2
ENV APP_VERSION=${APP_VERSION}

RUN addgroup -S qms \
    && adduser -S qms -G qms

WORKDIR /app

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/local/go/lib/time/zoneinfo.zip /app/zoneinfo.zip
ENV ZONEINFO=/app/zoneinfo.zip

COPY --from=builder /out/qms-api /app/qms-api
COPY --from=builder /out/qms-migrate /app/qms-migrate
COPY --from=builder /out/qms-seed /app/qms-seed

USER qms

EXPOSE 8080

ENTRYPOINT ["/app/qms-api"]

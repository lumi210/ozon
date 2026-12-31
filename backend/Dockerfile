FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN mkdir /out && for cmd in api worker cron migrator bootstrap adminapi adminbootstrap; do \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/$cmd ./cmd/$cmd; done

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata && addgroup -g 10001 erp && \
    adduser -D -H -u 10001 -G erp erp && mkdir -p /app/data && chown erp:erp /app/data
WORKDIR /app
COPY --from=build /out/ /app/
USER 10001:10001
EXPOSE 8080 8081
CMD ["/app/api"]

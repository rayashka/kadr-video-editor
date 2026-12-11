# ---- Этап 1: сборка статического бинарника -------------------------------
# go.mod не содержит внешних зависимостей, поэтому сборке нужна только сеть
# для скачивания образа, а не для загрузки модулей.
FROM golang:1.22-alpine AS build

WORKDIR /src

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY taskrunner ./taskrunner

# Тесты — как часть сборки: образ не соберётся, если тесты упали.
# CGO_ENABLED=0 — полностью статический бинарник без libc.
RUN CGO_ENABLED=0 go vet ./cmd/... ./internal/... ./taskrunner/... \
 && CGO_ENABLED=0 go test ./taskrunner/ \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/kadr ./cmd/server

# ---- Этап 2: минимальный образ с FFmpeg ----------------------------------
FROM alpine:3.21

# ffmpeg      — обработка медиа (включает libx264, libvpx, libopus, libmp3lame)
# ca-certificates, tzdata — корректная работа в контейнере
RUN apk add --no-cache ffmpeg ca-certificates tzdata \
 && addgroup -S -g 1000 kadr \
 && adduser -S -u 1000 -G kadr kadr

WORKDIR /app

COPY --from=build /out/kadr /app/kadr
COPY web/ /app/web/

# Каталоги для загрузок и результатов; в compose они монтируются с хоста.
RUN mkdir -p /app/uploads /app/outputs && chown -R kadr:kadr /app

USER kadr

ENV KADR_ROOT=/app

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -q --spider http://127.0.0.1:8080/api/health || exit 1

ENTRYPOINT ["/app/kadr"]

# Многоступенчатая сборка: на первом этапе компилируем, на втором — только готовый бинарник.
# Итоговый образ весит около 30 МБ и не содержит компилятора и исходников.

FROM golang:1.26-alpine AS build
WORKDIR /src
# Сначала зависимости — этот слой кэшируется, пока не меняются go.mod и go.sum.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app \
    && mkdir -p /data/uploads && chown -R app /data
# Каталог создан заранее с владельцем app: Docker скопирует права в новый том uploads,
# и сервер сможет сохранять фотографии, не работая от root.
USER app
ENV UPLOAD_DIR=/data/uploads
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8080
ENTRYPOINT ["api"]

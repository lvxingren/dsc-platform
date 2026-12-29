# Go API / worker 共用镜像：一次构建两个二进制，compose 里用 command 区分
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 dsc
COPY --from=build /out/api /out/worker /usr/local/bin/
USER dsc
WORKDIR /home/dsc
EXPOSE 8080
CMD ["api"]
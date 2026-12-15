FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/b2g-api ./cmd/b2g-api

FROM scratch
COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=go-builder /out/b2g-api /b2g-api
COPY --from=web-builder /src/web/out /web-dist
ENV WEB_DIST_DIR=/web-dist
EXPOSE 8090
ENTRYPOINT ["/b2g-api"]

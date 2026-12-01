FROM golang:1.27-alpine AS go
WORKDIR /src
COPY . .
RUN test -z "$(gofmt -l .)" \
 && go vet ./... \
 && go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mizan ./cmd/mizan \
 && GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o /out/web/mizan.wasm ./cmd/wasm \
 && cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" /out/web/

FROM node:24-alpine AS web
WORKDIR /app
COPY playground/package.json playground/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY playground/ ./
COPY --from=go /out/web/ ./public/
RUN npm run build

FROM alpine:3 AS cli
COPY --from=go /out/mizan /usr/local/bin/mizan
ENTRYPOINT ["mizan"]

FROM golang:1.27-alpine AS tools
RUN apk add --no-cache zstd brotli xz
WORKDIR /src
COPY . .
RUN go build -o /usr/local/bin/mizan-bench ./cmd/mizan-bench
ENTRYPOINT ["mizan-bench"]
CMD ["-corpus", "/corpus/clean", "-out", "/results/benchmarks.md"]

FROM nginx:alpine AS playground
COPY docker/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=web /app/dist/ /usr/share/nginx/html/
EXPOSE 80

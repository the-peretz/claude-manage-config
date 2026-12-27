FROM node:22-bookworm-slim AS dashboard
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/index.html web/tsconfig.json ./
COPY web/src ./src
RUN npm run build

FROM golang:1.27.5 AS build
WORKDIR /src
COPY --from=dashboard /src/web/dist /out/web
ENV GOMAXPROCS=2 CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY cmd/server ./cmd/server
RUN go build -p 1 -trimpath -o /out/cmc-server ./cmd/server \
    && mkdir -m 0700 /out/data

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/cmc-server /cmc-server
COPY --from=build /out/web /web/dist
COPY --from=build --chown=10001:10001 /out/data /data
ENV CMC_ADDR=:8080 CMC_DATABASE=/data/cmc.db CMC_WEB=/web/dist
USER 10001:10001
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/cmc-server"]

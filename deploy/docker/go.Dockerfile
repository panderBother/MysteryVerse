FROM golang:1.24-bookworm AS build

WORKDIR /src

COPY backend/go.mod backend/go.sum ./backend/
RUN cd backend && go mod download

COPY backend ./backend

RUN cd backend && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/db-seed ./cmd/db-seed

FROM alpine:3.22 AS runtime-base

RUN addgroup -S mysteryverse && adduser -S -G mysteryverse mysteryverse
WORKDIR /app

FROM runtime-base AS api

COPY --from=build /out/api /usr/local/bin/mysteryverse-api
USER mysteryverse
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/mysteryverse-api"]

FROM runtime-base AS migrate

COPY --from=build /out/migrate /usr/local/bin/mysteryverse-migrate
USER mysteryverse
ENTRYPOINT ["/usr/local/bin/mysteryverse-migrate"]
CMD ["--command=up"]

FROM runtime-base AS db-seed

COPY --from=build /out/db-seed /usr/local/bin/mysteryverse-db-seed
USER mysteryverse
ENTRYPOINT ["/usr/local/bin/mysteryverse-db-seed"]

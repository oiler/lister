# Builds lister for Fly.io. The image runs lister under Litestream, which
# streams the SQLite database to object storage when a bucket is configured.
FROM golang:1.27.4-alpine3.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/lister ./cmd/lister

FROM litestream/litestream:0.5.18 AS litestream

FROM alpine:3.24
RUN apk add --no-cache ca-certificates su-exec \
	&& addgroup -S -g 10001 lister && adduser -S -u 10001 -G lister -H -h /nonexistent lister
COPY --from=build /out/lister /usr/local/bin/lister
COPY --from=litestream /usr/local/bin/litestream /usr/local/bin/litestream
COPY deploy/litestream.yml /etc/litestream.yml
COPY deploy/entrypoint.sh /usr/local/bin/entrypoint.sh
ENV LISTER_ADDR=0.0.0.0:8080 LISTER_DB=/data/lister.db
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]

FROM golang:1.27-alpine AS builder

WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=$VERSION" -o /vmware-connector ./cmd/connector

FROM alpine:3.21

RUN adduser -D -u 1000 connector && mkdir -p /connector && chown connector:connector /connector
USER connector

COPY --from=builder /vmware-connector /dist/vmware-connector
COPY --chmod=755 docker-entrypoint.sh /entrypoint.sh

EXPOSE 9100

ENTRYPOINT ["/entrypoint.sh"]
CMD ["-config", "/etc/vmware-connector/config.yaml"]

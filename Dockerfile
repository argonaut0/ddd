############################
# STEP 1 build binary
############################
FROM golang:alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o /go/bin/ddd ./cmd
############################
# STEP 2 build image
############################
FROM scratch
# Copy ca-certs from builder since we need https
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
# Copy static binary
COPY --from=builder /go/bin/ddd /go/bin/ddd
# Mount your config here (or set DDD_CONFIG / pass -config).
ENV DDD_CONFIG=/etc/ddd/config.yaml
ENTRYPOINT ["/go/bin/ddd"]

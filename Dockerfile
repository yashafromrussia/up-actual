FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/up-actual ./cmd/up-actual

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/up-actual /usr/local/bin/up-actual
ENTRYPOINT ["/usr/local/bin/up-actual"]

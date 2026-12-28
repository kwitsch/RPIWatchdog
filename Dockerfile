# syntax=docker/dockerfile:1

# Runs on the build machine and cross-compiles, so no emulation is needed.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
COPY internal ./internal

ARG TARGETOS TARGETARCH TARGETVARIANT
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags="-s -w" -o /out/rpiwatchdog .

FROM scratch

# The service creates its health check socket in /app.
COPY --from=build --chmod=755 /out /app

# There is no USER on purpose: only root can open /dev/watchdog.

ENV RPIW_SERVEHEALTHSOURCE=false \
    RPIW_USEHEALTHSOURCE= \
    RPIW_VERBOSELOGGING=false \
    RPIW_HEALTHCHECKTIMEOUT=3

# Only used if RPIW_SERVEHEALTHSOURCE is true.
EXPOSE 1111

ENTRYPOINT ["/app/rpiwatchdog"]
CMD ["watch"]

HEALTHCHECK --interval=10s --timeout=2s --start-period=5s --retries=3 CMD ["/app/rpiwatchdog", "healthcheck"]

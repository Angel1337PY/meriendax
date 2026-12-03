# syntax=docker/dockerfile:1
# Imagen de MeriendaX: binario Go + Typst sobre distroless, sin shell y sin root.

ARG GO_VERSION=1.27

# Herramientas externas con versión y SHA-256 fijados.
FROM debian:bookworm-slim AS tools
ARG TAILWIND_VERSION=4.1.17
ARG TAILWIND_SHA256=cc115d9b6c4ede4e423bfea6a3cfc3f03e6c1702b7d910369b9540e2b4cf3860
ARG TYPST_VERSION=0.15.1
ARG TYPST_SHA256=a6d077d0a95eed5a2eba715b2dae06be954f624ccbf85758a03f389ded33118c
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl xz-utils \
 && rm -rf /var/lib/apt/lists/*
RUN curl -fsSL -o /usr/local/bin/tailwindcss \
      "https://github.com/tailwindlabs/tailwindcss/releases/download/v${TAILWIND_VERSION}/tailwindcss-linux-x64" \
 && echo "${TAILWIND_SHA256}  /usr/local/bin/tailwindcss" | sha256sum -c - \
 && chmod 0755 /usr/local/bin/tailwindcss
RUN curl -fsSL -o /tmp/typst.tar.xz \
      "https://github.com/typst/typst/releases/download/v${TYPST_VERSION}/typst-x86_64-unknown-linux-musl.tar.xz" \
 && echo "${TYPST_SHA256}  /tmp/typst.tar.xz" | sha256sum -c - \
 && tar -xJf /tmp/typst.tar.xz -C /usr/local/bin --strip-components=1 typst-x86_64-unknown-linux-musl/typst \
 && chmod 0755 /usr/local/bin/typst \
 && rm /tmp/typst.tar.xz

# CSS con Tailwind a partir de las plantillas.
FROM tools AS css
WORKDIR /src
COPY web ./web
RUN tailwindcss -i web/tailwind.css -o web/static/app.css --minify

# Binario estático.
FROM golang:${GO_VERSION} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY reports ./reports
COPY web ./web
COPY --from=css /src/web/static/app.css ./web/static/app.css
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/meriendax ./cmd/meriendax \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/meriendax /usr/local/bin/meriendax
COPY --from=tools /usr/local/bin/typst /usr/local/bin/typst
COPY --from=build --chown=65532:65532 /out/data /data
ENV MERIENDAX_DATA_DIR=/data \
    MERIENDAX_LISTEN=:8080 \
    MERIENDAX_TYPST=/usr/local/bin/typst \
    XDG_CACHE_HOME=/tmp
USER nonroot
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/usr/local/bin/meriendax", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/meriendax"]
CMD ["serve"]

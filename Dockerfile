# EN-US: Build stage: static binary (no CGO) with the version baked in.
# PT-BR: Etapa de build: binário estático (sem CGO) com a versão embutida.
FROM golang:1.27-alpine AS build
WORKDIR /src

# EN-US: Dependencies first, so this layer is reused while go.mod/go.sum do not change.
# PT-BR: Dependências primeiro, para esta camada ser reaproveitada enquanto go.mod/go.sum não mudam.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/shortener ./cmd/shortener

# EN-US: Runtime stage: distroless, no shell, non-root user. The user is numeric (65532 is
# "nonroot" in distroless) so Kubernetes can check runAsNonRoot.
# PT-BR: Etapa final: distroless, sem shell, com usuário não-root. O usuário é numérico (65532
# é o "nonroot" do distroless) para o Kubernetes conseguir verificar o runAsNonRoot.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/shortener /shortener
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/shortener"]

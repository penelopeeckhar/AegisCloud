FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN go vet ./... && go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /aegis-operator .

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.title="aegis-operator" \
      org.opencontainers.image.source="https://github.com/penelopeeckhar/AegisCloud"
COPY --from=build /aegis-operator /aegis-operator
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/aegis-operator"]

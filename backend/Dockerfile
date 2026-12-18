FROM golang:1.26-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd ./cmd
COPY backend/internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/gateway /gateway
COPY docs/openapi.yaml /docs/openapi.yaml
ENV OPENAPI_PATH=/docs/openapi.yaml
USER nonroot:nonroot
EXPOSE 8080 8081
ENTRYPOINT ["/gateway"]

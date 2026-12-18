FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mock-upstream .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mock-upstream /mock-upstream
USER nonroot:nonroot
EXPOSE 9000
ENTRYPOINT ["/mock-upstream"]

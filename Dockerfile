# syntax=docker/dockerfile:1.7

FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/authz-bench ./cmd/authz-bench

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/authz-bench /app/authz-bench
COPY policies /app/policies
USER nonroot
ENTRYPOINT ["/app/authz-bench"]
CMD ["demo"]

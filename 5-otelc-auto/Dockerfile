FROM golang:1.26-alpine AS build
RUN go install go.opentelemetry.io/otelc/tool/cmd/otelc@v1.2.1-0.20261127185825-6d5561d58dda
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go otel.instrumentation.go .
RUN CGO_ENABLED=0 otelc go build -o /shop .

FROM alpine:3.20
COPY --from=build /shop /shop
CMD ["/shop"]

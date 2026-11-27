FROM golang:1.26-alpine AS build
RUN go install go.opentelemetry.io/otelc/tool/cmd/otelc@v1.2.2
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 otelc go build -o /payment-mock .

FROM alpine:3.20
COPY --from=build /payment-mock /payment-mock
CMD ["/payment-mock"]

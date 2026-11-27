FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 go build -o /payment-mock .

FROM alpine:3.20
COPY --from=build /payment-mock /payment-mock
CMD ["/payment-mock"]

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum main.go ./
RUN go mod download
RUN CGO_ENABLED=0 go build -o /payment-mock .

FROM alpine:3.20
COPY --from=build /payment-mock /payment-mock
CMD ["/payment-mock"]

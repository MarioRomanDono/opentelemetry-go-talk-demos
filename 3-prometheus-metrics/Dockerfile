FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
RUN CGO_ENABLED=0 go build -o /shop .

FROM alpine:3.20
COPY --from=build /shop /shop
CMD ["/shop"]

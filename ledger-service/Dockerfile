FROM golang:1.25.10 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN GOOS=linux go build -o /app/ledger-service .

FROM alpine:3.18
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /app/ledger-service .
COPY --from=build /src/config ./config
EXPOSE 8082/tcp
ENTRYPOINT ["./ledger-service"]

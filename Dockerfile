## Build stage
FROM golang:1.25 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/discocord_gw .

## Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/
COPY --from=builder /out/discocord_gw ./discocord_gw
RUN chmod +x ./discocord_gw

EXPOSE 8080
CMD ["./discocord_gw"]

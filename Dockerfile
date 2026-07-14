FROM golang:1.23-alpine AS builder

WORKDIR /app

# Avoid sum.golang.org lookup when network is restricted (e.g. IPv6 unreachable)
ENV GOPROXY=https://proxy.golang.org,direct
ENV GONOSUMDB=*

RUN apk add --no-cache git

COPY go.mod ./
RUN go mod download
COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o main .

FROM alpine:3.19

RUN apk add --no-cache ca-certificates

WORKDIR /app
COPY --from=builder /app/main .

EXPOSE 8080

CMD ["./main"]

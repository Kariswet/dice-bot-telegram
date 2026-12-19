FROM golang:1.22-alpine3.20 AS builder

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata

COPY source/go.mod source/go.sum ./
RUN go mod download

# Copy only build inputs so source/.env is never added to an image layer.
COPY source/main.go ./
COPY source/config/ ./config/
COPY source/controller/ ./controller/
COPY source/model/ ./model/
COPY source/service/ ./service/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/dice-bot .

FROM alpine:3.20

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 bot \
    && adduser -S -D -H -u 10001 -G bot bot

ENV TZ=Asia/Jakarta
COPY --from=builder /app/dice-bot /app/dice-bot

USER bot:bot
ENTRYPOINT ["/app/dice-bot"]

FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/ledger ./cmd/ledger

FROM alpine:3.22

WORKDIR /app
COPY --from=builder /out/ledger /app/ledger
EXPOSE 50051
CMD ["/app/ledger"]

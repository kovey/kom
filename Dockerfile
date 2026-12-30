FROM golang:1.26.12 AS builder

WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/kom ./cmd/kom

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/kom /kom

USER nonroot:nonroot
EXPOSE 8081
ENTRYPOINT ["/kom"]

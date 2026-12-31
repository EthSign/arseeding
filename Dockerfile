FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=1 go build -mod=readonly -trimpath \
    -ldflags="-X github.com/everFinance/arseeding.Version=${VERSION}" \
    -o /out/arseeding ./cmd

FROM debian:trixie-slim
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/arseeding ./build/arseeding
EXPOSE 8080
ENTRYPOINT ["/app/build/arseeding"]

FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -mod=readonly -trimpath -o /out/arseeding ./cmd

FROM debian:trixie-slim
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/arseeding ./build/arseeding
EXPOSE 8080
ENTRYPOINT ["/app/build/arseeding"]

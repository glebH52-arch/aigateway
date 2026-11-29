FROM golang:1.27.2-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api ./api
COPY internal ./internal
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/aigateway ./cmd/aigateway

FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /out/aigateway /usr/local/bin/aigateway
USER 65532:65532
ENV GRPC_ADDRESS=0.0.0.0:50051
EXPOSE 50051
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/aigateway"]

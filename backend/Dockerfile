FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api
RUN CGO_ENABLED=0 go build -o /out/consumer ./cmd/consumer

FROM alpine:3 AS api
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8000
CMD ["api"]

FROM alpine:3 AS consumer
COPY --from=build /out/consumer /usr/local/bin/consumer
CMD ["consumer"]

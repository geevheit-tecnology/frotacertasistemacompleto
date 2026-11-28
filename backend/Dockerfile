FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api && CGO_ENABLED=0 go build -o /out/migrate ./cmd/migrate && CGO_ENABLED=0 go build -o /out/bootstrap ./cmd/bootstrap
FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 fleet
COPY --from=build /out/ /usr/local/bin/
USER fleet
EXPOSE 8080
CMD ["api"]

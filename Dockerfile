# Pin to a specific Go release for reproducible builds
FROM golang:1.26-alpine AS build

LABEL maintainer="Vincent Lark <vincent.lark@gmail.com>"

# gcc + musl required for go-sqlite3 (CGO)
RUN apk add --no-cache build-base

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o /dist/kisslists .

FROM alpine:3.21

WORKDIR /root/
COPY --from=build /dist/kisslists .

ENTRYPOINT ["/root/kisslists", "-database", "/kisslists/kisslists.sqlite"]

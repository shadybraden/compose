FROM docker.io/library/golang:1.27.4-alpine3.24 AS build
WORKDIR /src
COPY go.mod main.go main_test.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/egress . \
 && CGO_ENABLED=0 go test ./...

FROM docker.io/library/alpine:3.25
RUN apk upgrade --no-cache \
 && apk add --no-cache iptables
COPY --from=build /out/egress /usr/local/bin/egress
COPY entrypoint.sh /entrypoint.sh
ENTRYPOINT ["sh", "/entrypoint.sh"]

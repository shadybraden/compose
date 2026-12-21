FROM amneziavpn/amneziawg-go:3.1.20261221

LABEL maintainer="AmneziaVPN"

RUN apk add --no-cache bash curl iptables dumb-init

ENTRYPOINT [ "dumb-init", "/opt/amnezia/start.sh" ]

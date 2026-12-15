FROM alpine:3.21.10

LABEL maintainer="AmneziaVPN"

RUN apk add --no-cache bash iptables iproute2 openvpn easy-rsa netcat-openbsd dumb-init

ENV EASYRSA_BATCH=1
ENV PATH="/usr/share/easy-rsa:${PATH}"

ENTRYPOINT [ "dumb-init", "/opt/amnezia/start.sh" ]

FROM alpine:3.21.10

LABEL maintainer="AmneziaVPN"

# renovate: datasource=github-releases depName=XTLS/Xray-core
ARG XRAY_RELEASE=v26.11.9

RUN apk add --no-cache bash curl unzip iptables dumb-init \
  && curl -fL -o /tmp/xray.zip "https://github.com/XTLS/Xray-core/releases/download/${XRAY_RELEASE}/Xray-linux-64.zip" \
  && unzip /tmp/xray.zip -d /usr/bin/ \
  && chmod a+x /usr/bin/xray \
  && rm -f /tmp/xray.zip

ENTRYPOINT [ "dumb-init", "/opt/amnezia/start.sh" ]

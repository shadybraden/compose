# renovate: datasource=docker depName=git.holmlab.org/shady/nginx
ARG NGINX_VERSION=1.31.10

FROM git.holmlab.org/shady/nginx:${NGINX_VERSION}

COPY default.conf /etc/nginx/conf.d/default.conf
COPY --chown=101:101 site/ /usr/share/nginx/html/

EXPOSE 8088

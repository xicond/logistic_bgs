FROM nginx:1.27-alpine

RUN (sed -i 's/https/http/g' /etc/apk/repositories || true) && \
    (sed -i 's/dl-cdn.alpinelinux.org/dl-4.alpinelinux.org/g' /etc/apk/repositories || true) && \
    apk add --no-cache openssl bash curl && \
    mkdir -p /etc/nginx/certs /var/www/certbot

COPY nginx.conf /etc/nginx/nginx.conf
COPY conf.d/ /etc/nginx/conf.d/
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
  CMD wget -qO- http://127.0.0.1/gateway-healthz || exit 1

# Expose HTTP (80/tcp), HTTPS (443/tcp), and HTTP/3 QUIC (443/udp)
EXPOSE 80 443 443/udp

ENTRYPOINT ["/entrypoint.sh"]
CMD ["nginx", "-g", "daemon off;"]

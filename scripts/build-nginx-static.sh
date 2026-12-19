#!/bin/sh
set -eu

NGINX_VERSION="${NGINX_VERSION:-1.30.9}"
OUT_DIR="${1:-/out}"

apk add --no-cache \
    build-base linux-headers \
    openssl-dev openssl-libs-static \
    pcre2-dev pcre2-static \
    zlib-dev zlib-static

cd /tmp
wget -q "https://nginx.org/download/nginx-${NGINX_VERSION}.tar.gz"
tar xzf "nginx-${NGINX_VERSION}.tar.gz"
cd "nginx-${NGINX_VERSION}"

./configure \
    --prefix=/usr/local/xs-ui/nginx \
    --sbin-path=/usr/local/xs-ui/bin/nginx \
    --conf-path=/etc/nginx/nginx.conf \
    --pid-path=/run/nginx.pid \
    --lock-path=/run/nginx.lock \
    --error-log-path=/var/log/nginx/error.log \
    --http-log-path=/var/log/nginx/access.log \
    --http-client-body-temp-path=/var/cache/nginx/client_temp \
    --http-proxy-temp-path=/var/cache/nginx/proxy_temp \
    --http-fastcgi-temp-path=/var/cache/nginx/fastcgi_temp \
    --http-uwsgi-temp-path=/var/cache/nginx/uwsgi_temp \
    --http-scgi-temp-path=/var/cache/nginx/scgi_temp \
    --user=www-data --group=www-data \
    --with-http_ssl_module \
    --with-http_v2_module \
    --with-http_realip_module \
    --with-http_stub_status_module \
    --with-http_gzip_static_module \
    --with-stream \
    --with-stream_ssl_module \
    --with-stream_ssl_preread_module \
    --with-cc-opt="-O2" \
    --with-ld-opt="-static"

make -j"$(nproc)"
mkdir -p "$OUT_DIR"
cp objs/nginx "$OUT_DIR/nginx"
if readelf -lW "$OUT_DIR/nginx" | grep -q INTERP; then
    echo "nginx is dynamically linked" >&2
    exit 1
fi
cp conf/mime.types "$OUT_DIR/mime.types"
printf '%s\n' "$NGINX_VERSION" > "$OUT_DIR/nginx.version"
printf 'static\n' > "$OUT_DIR/nginx.buildinfo"
cat > "$OUT_DIR/nginx.conf" <<'CONF'
worker_processes auto;
pid /run/nginx.pid;
error_log /var/log/nginx/error.log;
events { worker_connections 1024; }
http {
    include /etc/nginx/mime.types;
    default_type application/octet-stream;
    access_log /var/log/nginx/access.log;
    sendfile on;
    keepalive_timeout 65;
    include /etc/nginx/conf.d/*.conf;
}
CONF

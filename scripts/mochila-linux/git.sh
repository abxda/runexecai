#!/bin/bash
# Se ejecuta DENTRO del contenedor base. Compila Git reubicable, con curl,
# OpenSSL y zlib enlazados dentro: no pide bibliotecas al equipo.
set -euxo pipefail
. /scripts/versiones.env
J="$(nproc)"
P=/opt/mochila/git
D=/opt/dep
B=/tmp/obra-git
rm -rf "$P" "$D" "$B" && mkdir -p "$B" && cd "$B"
rpm -q perl-core >/dev/null || timeout 300 dnf -y -q install perl-core >/dev/null   # OpenSSL lo necesita para configurarse

tar -xf "/w/descargas/zlib-$ZLIB_VERSION.tar.xz"
(cd "zlib-$ZLIB_VERSION" && CFLAGS="-O2 -fPIC" ./configure --static --prefix="$D" >/dev/null && make -j"$J" >/dev/null && make install >/dev/null)

tar -xf "/w/descargas/openssl-$OPENSSL_VERSION.tar.gz"
# Los certificados se leen de /etc/ssl, donde los guardan las distribuciones.
(cd "openssl-$OPENSSL_VERSION" && ./Configure linux-x86_64 no-shared no-tests no-docs no-module \
   --prefix="$D" --libdir=lib --openssldir=/etc/ssl >/dev/null && make -j"$J" >/dev/null 2>&1 && make install_sw >/dev/null 2>&1)

tar -xf "/w/descargas/curl-$CURL_VERSION.tar.xz"
(cd "curl-$CURL_VERSION" && PKG_CONFIG_PATH="$D/lib/pkgconfig" ./configure --prefix="$D" --disable-shared --enable-static \
   --with-openssl="$D" --with-zlib="$D" --with-ca-fallback --without-ca-bundle --without-ca-path \
   --without-libpsl --without-brotli --without-zstd --without-nghttp2 --without-nghttp3 --without-ngtcp2 \
   --without-libidn2 --without-librtmp --without-libssh2 --without-libgsasl \
   --disable-ldap --disable-ldaps --disable-rtsp --disable-dict --disable-telnet --disable-tftp --disable-pop3 \
   --disable-imap --disable-smtp --disable-gopher --disable-mqtt --disable-smb --disable-manual --disable-docs >/dev/null \
   && make -j"$J" >/dev/null && make install >/dev/null)
"$D/bin/curl" --version

tar -xf "/w/descargas/git-$GIT_VERSION.tar.xz"
cd "git-$GIT_VERSION"
OPTS=(prefix="$P" RUNTIME_PREFIX=YesPlease NO_GETTEXT=1 NO_TCLTK=1 NO_PERL=1 NO_PYTHON=1 NO_EXPAT=1 NO_OPENSSL=1 NO_RUST=1
      NO_RPATH=1 INSTALL_SYMLINKS=1 ZLIB_PATH="$D" CURL_CONFIG="$D/bin/curl-config"
      CURL_CFLAGS="-I$D/include" CURL_LDFLAGS="$("$D/bin/curl-config" --static-libs)"
      CFLAGS="-O2 -I$D/include" LDFLAGS="-L$D/lib")
make -j"$J" "${OPTS[@]}" >/w/registros/git-make.log 2>&1 || { tail -40 /w/registros/git-make.log; exit 1; }
make "${OPTS[@]}" strip install >/dev/null
mkdir -p "$P/licencias"
cp COPYING "$P/licencias/git-COPYING.txt"
cp "$B/curl-$CURL_VERSION/COPYING" "$P/licencias/curl-COPYING.txt"
cp "$B/openssl-$OPENSSL_VERSION/LICENSE.txt" "$P/licencias/openssl-LICENSE.txt"
cp "$B/zlib-$ZLIB_VERSION/LICENSE" "$P/licencias/zlib-LICENSE.txt"

# El Git verdadero queda en libexec; bin/git busca antes el almacén de
# certificados del equipo, que cada distribución guarda en un sitio distinto.
mv -f "$P/bin/git" "$P/libexec/git-core/git"
for l in "$P/libexec/git-core/"*; do
  [ -L "$l" ] && [ "$(readlink "$l")" = ../../bin/git ] && ln -sfn git "$l"
done
for l in "$P/bin/"*; do
  [ -L "$l" ] && [ "$(readlink "$l")" = git ] && ln -sfn "../libexec/git-core/$(basename "$l")" "$l"
done
cat > "$P/bin/git" <<'WRAP'
#!/bin/sh
here="$(dirname "$(readlink -f "$0")")"
if [ -z "${SSL_CERT_FILE:-}" ] && [ -z "${GIT_SSL_CAINFO:-}" ] && [ ! -e /etc/ssl/cert.pem ]; then
  for f in /etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/ssl/ca-bundle.pem \
           /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem; do
    if [ -r "$f" ]; then SSL_CERT_FILE="$f"; export SSL_CERT_FILE; break; fi
  done
fi
exec "$here/../libexec/git-core/git" "$@"
WRAP
chmod 755 "$P/bin/git"
ls -la "$P/bin"

# Prueba de reubicación.
rm -rf /tmp/otra-git && mkdir -p /tmp/otra-git && cp -a "$P" /tmp/otra-git/git && mv "$P" "$P.fuera"
G=/tmp/otra-git/git/bin/git
"$G" --version && "$G" --exec-path
ldd /tmp/otra-git/git/libexec/git-core/git | sort
cd /tmp && rm -rf repo && mkdir repo && cd repo
env -i PATH="/tmp/otra-git/git/bin:/usr/bin" HOME=/tmp sh -c 'git init -q . && echo hola > a.txt && git add a.txt && git -c user.name=p -c user.email=p@example.invalid commit -q -m uno && git log --oneline && git ls-remote https://github.com/git/git.git HEAD'
mv "$P.fuera" "$P"
rm -rf /w/etapa/git && mkdir -p /w/etapa && cp -a "$P" /w/etapa/git
du -sh /w/etapa/git

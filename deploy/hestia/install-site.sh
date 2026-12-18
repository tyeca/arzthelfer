#!/usr/bin/env bash
# Connects the HestiaCP web domain <domain> (the root, plus its www. alias) to
# the website containers (deploy/docker-compose.nginx.yml):
#   pages      -> site     127.0.0.1:8092
#   /booking/  -> booking  127.0.0.1:8093 (intro-call booking)
# The subdomains api./app./hooks. are handled by install.sh and stay untouched.
#
# Usage (as root, from the repo):  sudo bash deploy/hestia/install-site.sh [domain]
# Default domain: arzthelfer.com. Safe to run again after every update.
# Undo:  sudo /usr/local/hestia/bin/v-change-web-domain-proxy-tpl <user> arzthelfer.com default
set -euo pipefail

DOMAIN="${1:-arzthelfer.com}"
export HESTIA="${HESTIA:-/usr/local/hestia}"
BIN="$HESTIA/bin"
TPL_DIR="$HESTIA/data/templates/web/nginx"
HERE="$(cd "$(dirname "$0")" && pwd)"
TPL=arzthelfer-site

die() { echo "ОШИБКА: $*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || die "запустите через sudo: sudo bash deploy/hestia/install-site.sh"
[ -x "$BIN/v-change-web-domain-proxy-tpl" ] || die "HestiaCP не найден в $HESTIA"
[ -d "$TPL_DIR" ] || die "нет папки шаблонов nginx $TPL_DIR (Hestia без nginx?)"

curl -fsS -m 3 "http://127.0.0.1:8092/healthz" >/dev/null 2>&1 ||
	die "сайт не отвечает на 127.0.0.1:8092. Сначала: sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d --build site"

curl -fsS -m 3 "http://127.0.0.1:8093/healthz" >/dev/null 2>&1 ||
	echo "ВНИМАНИЕ: запись на звонок не отвечает на 127.0.0.1:8093 (запустите контейнер booking), страница /termin/ покажет ошибку"

confdir="$(ls -d /home/*/conf/web/"$DOMAIN" 2>/dev/null | head -n1 || true)"
[ -n "$confdir" ] || die "домен $DOMAIN не найден в Hestia (создайте его в панели: Web -> Add Web Domain)"
user="$(echo "$confdir" | cut -d/ -f3)"

line="$(grep -s "^DOMAIN='$DOMAIN'" "$HESTIA/data/users/$user/web.conf" || true)"
[ -n "$line" ] || die "нет записи о $DOMAIN в $HESTIA/data/users/$user/web.conf"
case "$line" in
	*"SSL='yes'"*) ;;
	*) echo "ВНИМАНИЕ: у $DOMAIN не включён SSL в Hestia. Включите: Web -> $DOMAIN -> SSL + Let's Encrypt" ;;
esac

echo "== Копирую шаблон nginx в $TPL_DIR"
install -m 0644 "$HERE/$TPL.tpl" "$HERE/$TPL.stpl" "$TPL_DIR/"

echo "== $DOMAIN (пользователь Hestia: $user) -> шаблон $TPL"
case "$line" in
	*"PROXY=''"*) "$BIN/v-add-web-domain-proxy" "$user" "$DOMAIN" "$TPL" ;;
	*) "$BIN/v-change-web-domain-proxy-tpl" "$user" "$DOMAIN" "$TPL" ;;
esac

echo "== Проверяю конфигурацию nginx"
nginx -t
systemctl reload nginx

# nginx needs a moment after the reload; retry each check a few times.
check() {
	local code=000
	for _ in 1 2 3 4 5; do
		code="$(curl -s -o /dev/null -m 10 -w '%{http_code}' "$1" || true)"
		[ "$code" = "200" ] && break
		sleep 2
	done
	echo "$code"
}

echo
echo "Готово. https://$DOMAIN/ -> HTTP $(check "https://$DOMAIN/")"
echo "(должно быть 200; английская версия: https://$DOMAIN/en/)"
echo "Запись на звонок: https://$DOMAIN/booking/slots -> HTTP $(check "https://$DOMAIN/booking/slots")"

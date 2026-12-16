#!/usr/bin/env bash
# Connects the HestiaCP web domains api./app./hooks.<domain> to the
# Arzthelfer containers (deploy/docker-compose.nginx.yml):
#   api.<domain>   -> api  127.0.0.1:8090  (/v1/..., /healthz)
#   hooks.<domain> -> api  127.0.0.1:8090  (/twilio/status, /openai)
#   app.<domain>   -> web  127.0.0.1:8091  (+ /v1/... -> api)
# The root domain (the future website) and every other site stay untouched.
#
# Usage (as root, from the repo):  sudo bash deploy/hestia/install.sh [domain]
# Default domain: arzthelfer.com. Safe to run again after every update.
# Undo for one subdomain:  sudo /usr/local/hestia/bin/v-change-web-domain-proxy-tpl <user> <subdomain> default
set -euo pipefail

BASE="${1:-arzthelfer.com}"
export HESTIA="${HESTIA:-/usr/local/hestia}"
BIN="$HESTIA/bin"
TPL_DIR="$HESTIA/data/templates/web/nginx"
HERE="$(cd "$(dirname "$0")" && pwd)"

die() { echo "ОШИБКА: $*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || die "запустите через sudo: sudo bash deploy/hestia/install.sh"
[ -x "$BIN/v-change-web-domain-proxy-tpl" ] || die "HestiaCP не найден в $HESTIA"
[ -d "$TPL_DIR" ] || die "нет папки шаблонов nginx $TPL_DIR (Hestia без nginx?)"

# The containers should already run; warn only, nginx will answer 502 until they do.
for port in 8090 8091; do
	if ! curl -fsS -m 3 "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
		echo "ВНИМАНИЕ: на 127.0.0.1:$port нет ответа /healthz (контейнер не запущен?)"
	fi
done

echo "== Копирую шаблоны nginx в $TPL_DIR"
for t in api app hooks; do
	install -m 0644 "$HERE/arzthelfer-$t.tpl" "$HERE/arzthelfer-$t.stpl" "$TPL_DIR/"
done

for t in api app hooks; do
	domain="$t.$BASE"
	tpl="arzthelfer-$t"

	# Hestia keeps each domain under /home/<user>/conf/web/<domain>.
	confdir="$(ls -d /home/*/conf/web/"$domain" 2>/dev/null | head -n1 || true)"
	[ -n "$confdir" ] || die "домен $domain не найден в Hestia (создайте его в панели: Web -> Add Web Domain)"
	user="$(echo "$confdir" | cut -d/ -f3)"

	line="$(grep -s "^DOMAIN='$domain'" "$HESTIA/data/users/$user/web.conf" || true)"
	[ -n "$line" ] || die "нет записи о $domain в $HESTIA/data/users/$user/web.conf"
	case "$line" in
		*"SSL='yes'"*) ;;
		*) echo "ВНИМАНИЕ: у $domain не включён SSL в Hestia. Включите: Web -> $domain -> SSL + Let's Encrypt" ;;
	esac

	echo "== $domain (пользователь Hestia: $user) -> шаблон $tpl"
	case "$line" in
		*"PROXY=''"*) "$BIN/v-add-web-domain-proxy" "$user" "$domain" "$tpl" ;;
		*) "$BIN/v-change-web-domain-proxy-tpl" "$user" "$domain" "$tpl" ;;
	esac
done

echo "== Проверяю конфигурацию nginx"
nginx -t
systemctl reload nginx

echo
echo "Готово. Проверка (каждая строка должна напечатать ok):"
for t in api hooks; do
	printf '  https://%s.%s/healthz -> ' "$t" "$BASE"
	curl -fsS -m 10 "https://$t.$BASE/healthz" || echo "нет ответа"
	echo
done
printf '  https://app.%s/ -> HTTP ' "$BASE"
curl -s -o /dev/null -m 10 -w '%{http_code}\n' "https://app.$BASE/" || echo "нет ответа"

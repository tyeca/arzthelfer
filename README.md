# Arzthelfer AI

Der intelligente Telefonassistent für Arztpraxen.

Сейчас в репозитории:

- **этап 1, фундамент платформы:** структура сервисов (api, worker, scheduler, migrate, web), PostgreSQL со схемой для многих практик и изоляцией данных (Row-Level Security), шифрование данных пациентов, очередь на Redis, логи, метрики, трейсинг, проверки здоровья, плавная остановка, Docker-образы без root, CI с проверками безопасности. Подробно: [docs/architecture.md](docs/architecture.md).
- **этап 2, первый AI-звонок (работает):** сервис звонит на немецкий номер, AI-ассистент по-немецки напоминает о приёме, понимает ответ и сохраняет структурированный результат (подтвердил / не придёт / перенос / перезвонить / нужен сотрудник). Пока звонок хранится в памяти и в файле, перевод на PostgreSQL будет на этапе 3.

> Архитектура продакшена, безопасность, право и стоимость: [docs/production-architecture.md](docs/production-architecture.md).

## Как это работает

```
curl POST /v1/calls
        │
        ▼
  api (Go) ──── Twilio Calls API ────► телефон пациента (+49…)
        ▲                                   │ взяли трубку
        │                                   ▼
        │                Twilio <Dial><Sip> ──► sip:proj_…@sip.api.openai.com (TLS)
        │                                   │
        │◄── webhook realtime.call.incoming ┘
        │
        ├── POST /v1/realtime/calls/{id}/accept  (модель, голос, инструкции на немецком, инструмент save_call_outcome)
        ├── WebSocket wss://api.openai.com/v1/realtime?call_id=…  (sideband: AI начинает разговор, мы получаем текст и результат)
        └── результат ─► лог + /data/calls.jsonl
```

- Звук идёт напрямую между Twilio и OpenAI. Наш сервер только управляет звонком и получает события.
- Звонить можно **только на немецкие номера (+49)** и только на номера из `ALLOWED_NUMBERS`. Это проверяется в коде.
- Звонки разрешены только с 8:00 до 20:00 по Берлину (настраивается).
- Детали приёма AI называет только после того, как собеседник подтвердил, что он и есть пациент. На автоответчик AI ничего не наговаривает.
- AI сразу представляется виртуальным ассистентом (требование EU AI Act о прозрачности).
- AI не меняет и не отменяет записи, а только фиксирует пожелание.

## Что нужно

- VPS с Linux и Docker (хватит 1 vCPU / 1 GB RAM). Подойдёт и сервер, где уже работает nginx с другими сайтами.
- Домен: поддомен с A-записью на IP VPS (у вас `call.tyeca.dev`).
- Аккаунт Twilio (**платный**, см. ниже) и ваш немецкий мобильный.
- Аккаунт OpenAI с пополненным балансом.

Примерная стоимость 2-минутного тестового звонка на немецкий мобильный: около $0.20 (Twilio + gpt-realtime-2.1). Актуальные цены смотрите на страницах Twilio Voice Pricing (Germany) и OpenAI Pricing.

> Тестируйте только на своих номерах и номерах добровольцев, которые согласились. Никаких реальных пациентских данных.

---

## Шаг 1. Twilio

1. **Переведите аккаунт с Trial на платный (Upgrade).** В триале Twilio блокирует `<Dial><Sip>`, а без него звонок нельзя соединить с OpenAI. Upgrade делается в Console через «Upgrade account» с пополнением баланса (pay-as-you-go, без абонентской платы).
2. **Подтвердите свой немецкий мобильный как Caller ID.** Console → Phone Numbers → Manage → **Verified Caller IDs** → *Add a new Caller ID*, введите номер в формате `+49170…`, подтвердите кодом из звонка или SMS. Этот номер будет отображаться у собеседника и пойдёт в `TWILIO_FROM_NUMBER`.
   - Покупать немецкий номер у Twilio для теста не нужно: физлицу его продадут только с бизнес-документами.
   - Номер с европейским (EEA) Caller ID важен и для цены: звонки на немецкие мобильные с ним заметно дешевле.
3. **Разрешите звонки в Германию.** Console → Voice → Settings → **Geo permissions**: включите Germany. Остальные страны можно выключить.
4. Скопируйте **Account SID** и **Auth Token** (Console → Account Info) в `.env`.

Номер, на который вы звоните (`to`), лучше брать не тот, с которого звоните. Например, From = ваш мобильный, а звоним на номер вашей девушки (с её согласия) или на вторую SIM. Номер получателя нужно указать в `ALLOWED_NUMBERS`.

## Шаг 2. OpenAI

1. На platform.openai.com создайте отдельный проект, например `arzthelfer`.
2. **Project ID:** Settings → Project → General → `proj_…` → в `OPENAI_PROJECT_ID`.
3. **API key:** создайте ключ **внутри этого проекта** (Settings → Project → API keys) → в `OPENAI_API_KEY`. Ключ из другого проекта не сможет принять звонок.
4. **Webhook:** Settings → Project → **Webhooks** → *Create*:
   - URL: `https://hooks.arzthelfer.com/openai` (прототип: `https://call.tyeca.dev/webhooks/openai`)
   - Событие: `realtime.call.incoming`
   - Сохраните и скопируйте **Signing secret** (`whsec_…`) → в `OPENAI_WEBHOOK_SECRET`. Его показывают один раз.
5. Проверьте, что на балансе есть деньги (Settings → Billing).

По умолчанию используется SIP-адрес `sip.api.openai.com`. Европейский адрес `sip-eu.api.openai.com` работает только для проекта с включённым хранением данных в ЕС (EU data residency), которое оформляется через отдел продаж OpenAI. На нашем первом звонке с `sip-eu` без этого OpenAI ответил на принятие звонка `HTTP 503`, и собеседник слышал гудки (скорее всего, причина именно в этом). Для тестов на своих номерах EU не нужен, а перед реальными пациентами нужен (см. раздел «Правовое»).

## Шаг 3. Деплой на VPS

Есть два варианта. Выберите один.

- **Вариант А: на сервере уже есть nginx** (сайты, панель вроде HestiaCP/VestaCP, почта). Порты 80/443 заняты, поэтому сервис слушает только `127.0.0.1:8090`, а nginx проксирует на него поддомен. Существующие сайты не затрагиваются. **Это ваш случай с `call.tyeca.dev`.**
- **Вариант Б: чистый VPS.** Traefik сам занимает 80/443 и выпускает сертификат.

### Общая часть

```bash
# Docker (если ещё нет): docker --version
curl -fsSL https://get.docker.com | sudo sh

# Код
cd /opt
sudo git clone https://github.com/tyeca/arzthelfer.git
cd arzthelfer

# Настройки
sudo cp .env.example .env
openssl rand -hex 32            # результат вставьте в ADMIN_TOKEN
sudo nano .env                  # заполните все значения
sudo chmod 600 .env
```

В `.env` для варианта А: `PUBLIC_BASE_URL=https://call.tyeca.dev`. Переменные `DOMAIN` и `ACME_EMAIL` нужны только варианту Б.

### Вариант А: рядом с существующим nginx

**1. Запустите сервис** (он будет доступен только с самого сервера):

```bash
cd /opt/arzthelfer
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d --build
curl http://127.0.0.1:8090/healthz      # должно вернуть: ok
```

Порт 8090 у вас свободен. Если когда-нибудь займёте его, задайте другой в `.env` через `API_HOST_PORT=…` и поменяйте `8090` в конфиге nginx.

**2. Узнайте, на каком IP слушают сайты панели.** У вас это `89.127.192.199`: проверка `sudo grep -rh "listen" /etc/nginx/conf.d/domains/ | sort -u`. Блок для поддомена должен слушать тот же адрес и на 80, и на 443. Если написать просто `listen 80` или `listen 443`, nginx на этот IP будет отдавать блоки панели: откроется чужой сайт, и certbot не пройдёт проверку. Готовые конфиги из `deploy/nginx/` уже написаны так, IP подставляется командой `sed`.

**3. HTTP-блок для выпуска сертификата.** Поддомен в панели (HestiaCP: Web) не заводите. Если уже завели, удалите его там, иначе панель и наш конфиг будут конфликтовать за `server_name call.tyeca.dev`.

```bash
sudo mkdir -p /var/www/letsencrypt
sudo sed 's/LISTEN_IP/89.127.192.199/' deploy/nginx/call.tyeca.dev.http.conf \
  | sudo tee /etc/nginx/conf.d/call.tyeca.dev.conf >/dev/null
sudo nginx -t && sudo systemctl reload nginx
```

Если `nginx -t` ругается, ничего не перезагружается и сайты продолжают работать. Пришлите вывод.
Если в `/etc/nginx/nginx.conf` нет строки `include /etc/nginx/conf.d/*.conf;` (проверка: `grep -n "conf.d" /etc/nginx/nginx.conf`), положите файл туда, куда подключаются остальные конфиги (`grep -n include /etc/nginx/nginx.conf`).

**4. Сертификат Let's Encrypt через certbot** (webroot, конфиги nginx certbot не трогает):

```bash
sudo apt update && sudo apt install -y certbot
sudo certbot certonly --webroot -w /var/www/letsencrypt -d call.tyeca.dev \
  --deploy-hook "systemctl reload nginx"
```

Продление дальше происходит автоматически (systemd-таймер certbot), после продления nginx перезагружается.

Другой рабочий способ: `sudo apt install -y python3-certbot-nginx && sudo certbot --nginx -d call.tyeca.dev`. Тогда certbot сам допишет в `/etc/nginx/conf.d/call.tyeca.dev.conf` строки для SSL и редирект, и шаг 5 можно пропустить. Проверьте только, что certbot поставил `listen 89.127.192.199:443 ssl`, а не просто `listen 443 ssl`.

**5. Полный HTTPS-конфиг:**

```bash
sudo sed 's/LISTEN_IP/89.127.192.199/' deploy/nginx/call.tyeca.dev.conf \
  | sudo tee /etc/nginx/conf.d/call.tyeca.dev.conf >/dev/null
sudo nginx -t && sudo systemctl reload nginx
curl https://call.tyeca.dev/healthz      # должно вернуть: ok
```

Наружу открыты только `/healthz`, `/api/…` и `/webhooks/…`, всё остальное отдаёт 404. WebSocket через nginx не нужен: соединение с OpenAI сервис открывает сам, исходящее.

Логи: `sudo docker compose -f deploy/docker-compose.nginx.yml logs -f api`.
Обновление: `git pull && sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d --build`.

### Адреса arzthelfer.com через HestiaCP

Основные адреса продукта. Домены заводятся в панели HestiaCP (Web → Add Web Domain, SSL + Let's Encrypt), а скрипт переключает их nginx-шаблон на наши контейнеры. Корневой `arzthelfer.com` (будущий сайт) и остальные сайты не трогаются. Прототип на `call.tyeca.dev` продолжает работать: тот же контейнер отвечает и на старые пути `/api/…` и `/webhooks/…`.

| Адрес | Куда | Что открыто наружу |
|---|---|---|
| `https://api.arzthelfer.com` | api (`127.0.0.1:8090`) | `/v1/…`, `/healthz` |
| `https://hooks.arzthelfer.com` | api (`127.0.0.1:8090`) | `POST /twilio/status`, `POST /openai`, `/healthz` |
| `https://app.arzthelfer.com` | web (`127.0.0.1:8091`) | панель; `/v1/…` уходит в api (тот же адрес, без CORS) |

В `.env`:

```
PUBLIC_BASE_URL=https://api.arzthelfer.com
HOOKS_BASE_URL=https://hooks.arzthelfer.com
```

Запуск и подключение доменов:

```bash
cd /opt/arzthelfer
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d --build api
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d --build web
sudo bash deploy/hestia/install.sh
```

**Режим панели.** Пока api с PostgreSQL не запущен на сервере, панель собирается в демо-режиме (`WEB_API_MODE=demo`, по умолчанию): все пациенты и разговоры выдуманы и живут только в браузере, звонков нет. Вход: `demo@praxis-sommer.example` / `demo2026` (подсказка есть на странице входа). Новый «звонок» в демо завершается сам примерно через 8 секунд с расшифровкой. Когда api с PostgreSQL запущен (PR #12), впишите `WEB_API_MODE=http` в `.env` и пересоберите `web`: панель начнёт работать с настоящими данными, вход — логин из `admin seed-demo`. Контракт панели и api: [docs/api-panel-v1.md](docs/api-panel-v1.md).

Шаблоны лежат в `deploy/hestia/` и копируются в `/usr/local/hestia/data/templates/web/nginx/`. Hestia сама продлевает сертификаты. Вернуть поддомен на обычный шаблон: `sudo /usr/local/hestia/bin/v-change-web-domain-proxy-tpl <пользователь> api.arzthelfer.com default`.

В Twilio ничего менять не нужно: адрес для статусов звонка сервис передаёт Twilio сам при каждом звонке (`HOOKS_BASE_URL/twilio/status`). В OpenAI поменяйте URL вебхука на `https://hooks.arzthelfer.com/openai` (Шаг 2).

### Сайт arzthelfer.com

Публичный сайт для врачей: немецкий (главная, `https://arzthelfer.com/`) и английский (`/en/`), разделы «что делает», «как работает», безопасность, тарифы с калькулятором стоимости, FAQ, запрос демо, Impressum и Datenschutz (пока заглушки, заполнить до запуска). Исходники в `apps/site/`, сборка без зависимостей (`node apps/site/build.mjs`), трекинга и cookies нет, внешних скриптов нет. Шрифт Nunito (лицензия SIL OFL) лежит на нашем сервере в `apps/site/static/fonts/`, Google Fonts не используется.

- **Цены** меняются в одном файле: `apps/site/pricing.mjs` (абонплата и цена минуты, без НДС). Тексты, карточка тарифа и калькулятор берут цифры оттуда.
- **Тексты**: `apps/site/content/de.mjs` и `en.mjs`. Новый язык: скопировать `en.mjs`, перевести, добавить в список `languages` в `build.mjs`. Тест (`node --test apps/site/site.test.mjs`) не даст собрать сайт, если в каком-то языке не хватает текста или битая ссылка.
- **Почта для заявок** (`kontakt@arzthelfer.com` по умолчанию): `SITE_CONTACT_EMAIL=...` в `.env`. Ящик нужно создать в HestiaCP (Mail).

**Запись на звонок** (`/termin/`, `/en/book/`): выбор языка разговора (немецкий: Hanna Bergen; русский и английский: Daniel Che), календарь со свободными слотами и форма. У каждого ведущего свой календарь и своя почта. Ведущие описаны в двух местах, которые должны совпадать (это проверяет тест): `apps/site/hosts.mjs` (имя, фото, языки) и `BOOKING_HOSTS` в `deploy/docker-compose.nginx.yml`. Работает свой сервис `booking` (`apps/booking`, `internal/modules/booking`), без Calendly и других внешних сервисов. Слоты: по будням 09:00–17:00 по Берлину, 30 минут, не раньше чем через 12 часов, на 30 дней вперёд, без общенемецких праздников. Один слот нельзя занять дважды. Брони лежат в файле на томе `bookingdata` и удаляются через 30 дней после встречи. После брони гость получает письмо-подтверждение с файлом для календаря, а ведущий получает письмо о новой встрече (ответ на него уходит гостю). Ссылку на видеозвонок нужно отправить гостю вручную.

Настройки в `.env` (все необязательные):

```
BOOKING_HANNA_EMAIL=kontakt@arzthelfer.com     # куда приходят записи к Hanna
BOOKING_DANIEL_EMAIL=kontakt@arzthelfer.com    # куда приходят записи к Daniel
BOOKING_DAY_START=09:00
BOOKING_DAY_END=17:00
BOOKING_BLOCKED_DATES=2026-12-24,2026-12-31     # отпуск и выходные дни
SMTP_HOST=mail.arzthelfer.com                   # почтовый сервер (Hestia: Mail)
SMTP_PORT=587
SMTP_USER=kontakt@arzthelfer.com
SMTP_PASSWORD=пароль-ящика
SMTP_FROM=Arzthelfer AI <kontakt@arzthelfer.com>
```

Без `SMTP_HOST` брони сохраняются, но письма никто не получает. Посмотреть все брони: `sudo docker run --rm -v arzthelfer_bookingdata:/d:ro alpine cat /d/bookings.jsonl`.

Выкладка: контейнер `site` слушает `127.0.0.1:8092`, `booking` слушает `127.0.0.1:8093`, скрипт переключает в Hestia корневой домен (и `www.`, он перенаправляется на `arzthelfer.com`) на них:

```bash
cd /opt/arzthelfer
git pull
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d --build site booking
sudo bash deploy/hestia/install-site.sh
```

Обновить сайт после правок: `git pull` и снова команда `up -d --build site booking`. Вернуть домен на обычный шаблон Hestia: `sudo /usr/local/hestia/bin/v-change-web-domain-proxy-tpl <пользователь> arzthelfer.com default`.

### Вариант Б: чистый VPS с Traefik

```bash
cd /opt/arzthelfer
sudo docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
curl https://calls.ваш-домен.de/healthz      # должно вернуть: ok
```

Если `healthz` не отвечает, проверьте A-запись домена (`dig calls.ваш-домен.de`), открыты ли порты 80/443 (`sudo ufw allow 80,443/tcp`) и логи Traefik: `docker compose -f deploy/docker-compose.yml logs traefik`.

> Ниже команды даны для варианта А (`deploy/docker-compose.nginx.yml`). Для варианта Б подставьте `deploy/docker-compose.yml`.

## Шаг 4. Тестовый звонок

На VPS (или с любого компьютера):

```bash
export TOKEN=ваш_ADMIN_TOKEN

curl -s -X POST https://api.arzthelfer.com/v1/calls \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "to": "+49170xxxxxxx",
    "patient_name": "Max Mustermann",
    "practice_name": "Arztpraxis Müller",
    "appointment_at": "2026-12-16T10:30:00+01:00"
  }'
```

В ответе будет `id` звонка. Телефон зазвонит, после ответа AI скажет примерно:

> Guten Tag, hier ist der virtuelle Telefonassistent der Arztpraxis Müller. Spreche ich mit Max Mustermann?

Попробуйте разные ответы: «Ja, ich komme», «Nein, da kann ich nicht», «Können Sie mich später zurückrufen?», «Ich habe eine Frage zu meinem Befund», «Falsche Nummer».

Результат:

```bash
curl -s https://api.arzthelfer.com/v1/calls/<id> -H "Authorization: Bearer $TOKEN"
```

```json
{
  "status": "done",
  "result": {
    "outcome": "callback_requested",
    "patient_verified": true,
    "callback_wish": "morgen nach 16 Uhr",
    "summary": "Patient kann den Termin nicht wahrnehmen und bittet um Rückruf morgen nach 16 Uhr."
  },
  "transcript": [ … ]
}
```

Все завершённые звонки также дописываются построчно в `/data/calls.jsonl` внутри контейнера:

```bash
sudo docker compose -f deploy/docker-compose.nginx.yml cp api:/data/calls.jsonl ./calls.jsonl
```

Внимание: статус в `/api/calls/<id>` хранится в памяти и пропадает после перезапуска контейнера. Файл `calls.jsonl` сохраняется в volume.

### Сценарий «сообщение» (демо-звонок)

Вместо напоминания AI может передать короткое личное сообщение. Он представляется виртуальным ассистентом Arzthelfer AI и уточняет имя собеседника. После подтверждения сервер сам запускает ответ, в котором AI произносит `message` почти дословно. `message_delivered` засчитывается, только если этот ответ прозвучал до конца. Поля `practice_name` и `appointment_at` для этого сценария не нужны.

```bash
curl -s -X POST https://api.arzthelfer.com/v1/calls \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"to":"+49170xxxxxxx","scenario":"message","patient_name":"Hanna Bergen",
       "message":"Ihre Idee beginnt Wirklichkeit zu werden: Dies ist der erste echte Anruf Ihres KI-Telefonassistenten."}'
```

Результат будет `message_delivered`, `wrong_person` или `voicemail`.

### Возможные результаты (`outcome`)

| Значение | Смысл |
|---|---|
| `confirmed` | Пациент подтвердил приём |
| `cannot_attend` | Не сможет прийти |
| `reschedule_requested` | Хочет перенести, практике нужно перезвонить |
| `callback_requested` | Просит перезвонить позже (время в `callback_wish`) |
| `needs_staff` | Вопрос для сотрудника (медицинский, рецепт, жалоба, экстренный случай) |
| `wrong_person` | Ответил не пациент, детали не раскрывались |
| `voicemail` | Автоответчик, сообщение не оставлено |
| `other` | Другое, см. `summary` |
| `message_delivered` | Сценарий «сообщение»: сообщение передано |
| `no_answer` / `busy` / `failed` | Не дозвонились (ставит система) |
| `no_result` | Разговор оборвался до результата (ставит система) |

## Если что-то не работает

| Симптом | Что проверить |
|---|---|
| `422 only German numbers` / `not in ALLOWED_NUMBERS` | Номер в формате `+49…` и есть в `ALLOWED_NUMBERS` |
| `422 outside allowed calling hours` | Время по Берлину вне `CALL_HOUR_FROM`–`CALL_HOUR_TO` |
| `502` с ошибкой Twilio 21210 / 21212 | `TWILIO_FROM_NUMBER` не подтверждён как Verified Caller ID |
| Ошибка Twilio 13227 / 21215 | Германия не включена в Geo permissions |
| Слышно «… is not available on trial accounts» | Аккаунт Twilio ещё в триале, нужен Upgrade |
| Телефон звонит, после ответа тишина и сброс | В логах нет `call accepted`: проверьте вебхук OpenAI (URL, событие `realtime.call.incoming`, секрет) и что API-ключ из того же проекта. Также смотрите Twilio Console → Monitor → Call logs → SIP-ветку. Можно попробовать `TWILIO_SIP_EDGE=` (пусто) |
| `https://call.tyeca.dev/healthz` даёт 502 | Контейнер не запущен или слушает другой порт: `curl http://127.0.0.1:8090/healthz` на сервере и логи api |
| `healthz` открывает чужой сайт или certbot не проходит проверку | В `listen` блока стоит не тот IP: он должен совпадать с IP других сайтов на порту 80 |
| После ответа гудки, в логах `accept: HTTP 503` | Проверьте, что `TWILIO_SIP_SECURE=false` (SRTP — вероятная причина 503: в инструкциях Twilio для OpenAI используется только TLS). `OPENAI_SIP_HOST=sip-eu…` без EU data residency у проекта (вероятная причина): поставьте `sip.api.openai.com`. Если 503 остаётся, проверьте баланс OpenAI и пришлите `x-request-id` из лога |
| В логах `bad signature` | `PUBLIC_BASE_URL` должен в точности совпадать с адресом, который знают Twilio и OpenAI (https, без слеша в конце); `OPENAI_WEBHOOK_SECRET` от того же вебхука |

Логи: `sudo docker compose -f deploy/docker-compose.nginx.yml logs -f api`. Там видно результат (`outcome saved`) и статусы Twilio. Реплики AI и собеседника (`assistant said`, `patient said`) пишутся в лог, только если в `.env` стоит `LOG_CALL_CONTENT=true`: это удобно на тестах, но в продакшене расшифровки с медицинскими данными не должны попадать в логи. Полная расшифровка всегда есть в `GET /api/calls/<id>`.
Реплики собеседника тоже попадают в лог (`patient said`) и в `transcript`: по умолчанию их расшифровывает `gpt-transcribe`. Выключить можно через `OPENAI_TRANSCRIPTION_MODEL=off`.

## Структура репозитория

```
apps/
  api/        HTTP-сервис: API звонков + вебхуки Twilio и OpenAI (работает)
  worker/     выполняет задания из очереди (звонки по задачам: этап 3)
  scheduler/  находит задачи, которым пора звонить, и ставит их в очередь
  migrate/    применяет миграции базы данных (запускается один раз на релиз)
  web/        веб-панель практики (React + TypeScript + Vite): вход, Dashboard, Aufgaben, Anrufe, Patienten, Szenarien
  site/       публичный сайт arzthelfer.com (DE/EN, тарифы с калькулятором, страница записи), статика без зависимостей
  booking/    запись на ознакомительный звонок с сайта (свободные слоты, брони, письма с .ics)
internal/
  platform/   общая основа всех сервисов
    app/ env/ logging/ telemetry/ health/ httpserver/
    database/   пул PostgreSQL, транзакции с изоляцией практик, миграции (migrations/*.sql)
    fieldcrypto/ шифрование полей (AES-256-GCM) и слепой индекс для поиска
    queue/      надёжная очередь на Redis Streams
    redisclient/
  config/     настройки звонков (Twilio, OpenAI, правила)
  modules/
    calls/            сценарии, жизненный цикл звонка, результаты
    tasks/            задачи на звонок: диспетчер (scheduler) и исполнитель (worker)
    telephony/twilio/ voiceai/openai/
    tenants/ patients/ scenarios/   зарезервировано (этапы 3–5)
deploy/
  Dockerfile                 Go-сервисы (APP=api|worker|scheduler|migrate), distroless, без root
  Dockerfile.web             веб-панель на nginx без root
  Dockerfile.site            публичный сайт на nginx без root
  docker-compose.nginx.yml   VPS вариант А: только api на 127.0.0.1:8090 (ваш сервер)
  docker-compose.yml         VPS вариант Б: Traefik (HTTPS) + api
  docker-compose.dev.yml     всё для локальной разработки: PostgreSQL, Redis, миграции, worker, scheduler, web
  nginx/                     конфиги nginx
.github/workflows/ci.yml     проверки на каждый PR
```

## Разработка

Нужны Go 1.26, Node.js 24 и Docker.

```bash
make dev                # PostgreSQL, Redis, миграции, worker, scheduler, web (http://localhost:8081)
make test               # Go-тесты
make test-integration   # Go-тесты вместе с PostgreSQL и Redis (после make dev)
make lint               # golangci-lint, включая gosec
make web                # проверки и сборка веб-панели
```

Каждый PR проходит CI: форматирование, `go vet`, тесты с race-детектором на настоящих PostgreSQL и Redis, golangci-lint с gosec, govulncheck, проверки веб-панели и `npm audit`, сборка всех Docker-образов и их сканирование Trivy, поиск секретов и ошибок конфигурации в репозитории.

## Правовое (кратко, для тестового этапа)

- Только свои номера и добровольцы с явного согласия, без реальных данных пациентов.
- Перед работой с настоящими практиками понадобятся: договоры AVV (DSGVO ст. 28) с Twilio и OpenAI, решение по EU data residency, правовая оценка §203 StGB и согласия пациентов на звонки (§7 UWG), а также уведомление о записи и обработке разговоров.

## Что дальше (этап 3)

Звонки и результаты в PostgreSQL вместо памяти и файла, API задач и пациентов, звонки из очереди через worker, повторные попытки по правилам практики, настраиваемые сценарии. Затем веб-панель (этап 4) и SaaS-функции: вход, роли, тарифы (этап 5).

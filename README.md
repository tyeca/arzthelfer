# Arzthelfer AI

Der intelligente Telefonassistent für Arztpraxen.

Сейчас в репозитории:

- **этап 1, фундамент платформы:** структура сервисов (api, worker, scheduler, migrate, web), PostgreSQL со схемой для многих практик и изоляцией данных (Row-Level Security), шифрование данных пациентов, очередь на Redis, логи, метрики, трейсинг, проверки здоровья, плавная остановка, Docker-образы без root, CI с проверками безопасности. Подробно: [docs/architecture.md](docs/architecture.md).
- **этап 2, первый AI-звонок (работает):** сервис звонит на немецкий номер, AI-ассистент по-немецки напоминает о приёме, понимает ответ и сохраняет структурированный результат.
- **этап 3, бизнес-логика:** пациенты с историей согласий, сценарии (напоминание, подтверждение, отмена, просьба перезвонить, сообщение), задачи звонков с повторными попытками и передачей сотруднику, вход сотрудников практики, API `/v1` для панели. Всё в PostgreSQL, звонки набирает worker. Подробно: [docs/business-logic.md](docs/business-logic.md).

> Архитектура продакшена, безопасность, право и стоимость: [docs/production-architecture.md](docs/production-architecture.md).

## Как это работает

```
панель (app.arzthelfer.com) ── POST /v1/tasks ──► api ──► PostgreSQL (задача pending)
                                                            │
scheduler: каждые 5 с «кому пора звонить?» ─► Redis-очередь ┘
                                                │
worker: проверяет согласие, номер, окно звонков ┴─ Twilio Calls API ──► телефон пациента (+49…)
                                                                          │ взяли трубку
                                     Twilio <Dial><Sip> ──► sip:proj_…@sip.api.openai.com (TLS)
                                                                          │
api ◄── webhook realtime.call.incoming (hooks.arzthelfer.com/openai) ─────┘
 ├── accept (модель, голос, инструкции сценария на немецком, инструмент save_call_outcome)
 ├── WebSocket sideband: AI начинает разговор, мы получаем текст и результат
 └── результат и расшифровка (зашифрованы) ─► PostgreSQL ─► повтор / готово / сотруднику
```

- Звук идёт напрямую между Twilio и OpenAI. Наш сервер только управляет звонком и получает события.
- Звонить можно **только на немецкие номера (+49)**, только пациентам с согласием на звонки и, пока идут тесты, только на номера из `ALLOWED_NUMBERS`. Это проверяется в коде перед каждым набором.
- Звонки только в окно практики (по умолчанию 8:00–20:00 по Берлину), не по воскресеньям и не в общегерманские праздники. Задача вне окна сама переносится на ближайшее разрешённое время.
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
sudo nano .env                  # заполните значения Twilio и OpenAI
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

Наружу открыты только `/healthz`, `/api/…` (с этапа 3 отдаёт 404) и `/webhooks/…`, всё остальное отдаёт 404. WebSocket через nginx не нужен: соединение с OpenAI сервис открывает сам, исходящее.

Логи: `sudo docker compose -f deploy/docker-compose.nginx.yml logs -f api`.
**Автообновление (рекомендуется).** Один раз на сервере: `cd /opt/arzthelfer && git pull && sudo bash deploy/autoupdate/install.sh`. После этого сервер каждые 5 минут сам проверяет `main` на GitHub и при новом коммите пересобирает образы по одному и перезапускает сервисы (`.env` не трогается, миграции применяются сами). Заходить на сервер для обновлений больше не нужно. Журнал: `journalctl -u arzthelfer-update -n 100`. Выключить: `systemctl disable --now arzthelfer-update.timer`.

Обновление: образы собирает GitHub (workflow «Images» после каждого слияния в main), сервер их только скачивает, компилировать на VPS ничего не нужно:

```bash
git pull
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env --profile tools pull
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d
```

Один раз перед первым `pull` сервер входит в GitHub Container Registry (образы приватные): GitHub → Settings → Developer settings → Personal access tokens → Tokens (classic) → Generate new token, галочка только `read:packages`. Затем `echo ТОКЕН | sudo docker login ghcr.io -u tyeca --password-stdin`. Собрать на самом сервере (нужно ~3 ГБ свободной памяти и диска): `up -d --build`.

### Адреса arzthelfer.com через HestiaCP

Основные адреса продукта. Домены заводятся в панели HestiaCP (Web → Add Web Domain, SSL + Let's Encrypt), а скрипт переключает их nginx-шаблон на наши контейнеры. Корневой `arzthelfer.com` (будущий сайт) и остальные сайты не трогаются. Прототип на `call.tyeca.dev` продолжает работать: тот же контейнер отвечает на старые пути `/webhooks/…`, а прототипный `/api/calls` с этапа 3 убран (звонки только через задачи).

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

## Шаг 4. База данных и демо-практика

Пароли базы, Redis и ключи шифрования генерируются на сервере и дописываются в `.env` (один раз):

```bash
cd /opt/arzthelfer
sudo bash -c 'f=.env; add(){ grep -q "^$1=." $f || { sed -i "/^$1=/d" $f; echo "$1=$2" >> $f; }; }
add POSTGRES_PASSWORD $(openssl rand -hex 24)
add APP_DB_PASSWORD $(openssl rand -hex 24)
add SCHEDULER_DB_PASSWORD $(openssl rand -hex 24)
add REDIS_PASSWORD $(openssl rand -hex 24)
add FIELD_ENCRYPTION_KEYS k1:$(openssl rand -base64 32)
add BLIND_INDEX_KEY $(openssl rand -base64 32)'
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env up -d --build
```

> Сохраните копию `.env` в надёжном месте (например, в менеджере паролей). Без `FIELD_ENCRYPTION_KEYS` зашифрованные имена, телефоны и расшифровки прочитать невозможно.

Демо-практика «Hausarztpraxis Dr. Sommer» с вымышленными пациентами, историей звонков и вашим номером для настоящего тестового звонка:

```bash
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env run --rm admin \
  seed-demo -email ваш@email.de -test-phone +49170xxxxxxx -test-name "Max Mustermann"
```

Команда напечатает логин и пароль для панели `https://app.arzthelfer.com`. Номера демо-пациентов взяты из диапазона, который Bundesnetzagentur зарезервировала для фильмов (030 23125 xxx): туда никто не дозвонится, а `ALLOWED_NUMBERS` всё равно пропускает только ваш номер.

Другие команды: `admin create-tenant -slug praxis-x -name "Praxis X"` и `admin create-user -tenant praxis-x -email ... -name ... [-role staff]`.

### Своя тестовая практика: врачи как пациенты в панели

Если вы хотите сами заводить врачей в панели (Patienten → Person anlegen) и ставить им звонки, создайте себе практику с флагом `-trusted`: всем её пациентам можно звонить без `allow-number`. Флаг ставит только оператор на сервере, сама панель его изменить не может.

```bash
C="sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env run --rm admin"
$C create-tenant -slug praxis-test -name "Praxis Arzthelfer Test" -trusted
$C create-user -tenant praxis-test -email ваша@почта.de -name "Ваше Имя"
```

Вводите в такой практике только номера людей, которые подписали согласие тестировщика. Снять флаг: `admin trust-practice -tenant praxis-test -off`.

### Врачи-тестировщики

Каждый врач-тестировщик получает свою тестовую практику: вход в панель, стандартные сценарии и самого себя как единственного «пациента» со своим номером. Номер сразу попадает в список разрешённых, перезапуск не нужен. Перед этим врач подписывает согласие тестировщика: [docs/tester-einwilligung.md](docs/tester-einwilligung.md).

```bash
sudo docker compose -f deploy/docker-compose.nginx.yml --env-file .env run --rm admin \
  add-tester -slug test-dr-keller -practice "Praxis Dr. Keller" \
  -email keller@example.de -name "Dr. Lena Keller" -phone +49170xxxxxxx
```

Команда печатает логин и пароль (один раз). Повторный запуск с тем же `-slug` выдаёт новый пароль, данные остаются. Врач входит на `https://app.arzthelfer.com`, ставит задачу себе (Aufgaben → neue Aufgabe) и через несколько секунд получает звонок, если сейчас 8–20 часов, не воскресенье и не праздник. Иначе звонок переносится на начало следующего окна.

Если врач добавит в своей практике других «пациентов», им никто не позвонит: задача уйдёт сотруднику с причиной `number_not_allowed`. Так реальные пациенты защищены, даже если кто-то по ошибке введёт их номер.

Список разрешённых номеров (сами номера не хранятся, только метки): `admin list-allowed`. Разрешить номер без новой практики: `admin allow-number -phone +49... -label "Hanna"`. Убрать: `admin disallow-number -phone +49...`.

## Шаг 5. Тестовый звонок

В панели: Patienten → «Max Mustermann» → новая задача (Aufgaben) со сценарием «Terminerinnerung» и временем приёма. Через несколько секунд worker наберёт номер. Результат появится в Aufgaben и Anrufe, вместе с расшифровкой.

То же через API (cookie сохраняется в файл `jar`):

```bash
H='-H X-Requested-With:arzthelfer -H Content-Type:application/json'
curl -s -c jar $H -X POST https://api.arzthelfer.com/v1/auth/login -d '{"email":"ваш@email.de","password":"пароль из seed-demo"}'
curl -s -b jar "https://api.arzthelfer.com/v1/patients?query=Max"     # id пациента
curl -s -b jar https://api.arzthelfer.com/v1/scenarios               # id сценария reminder
curl -s -b jar $H -X POST https://api.arzthelfer.com/v1/tasks \
  -d '{"patient_id":"<id пациента>","scenario_id":"<id сценария>","appointment_at":"2026-12-18T10:30:00+01:00"}'
curl -s -b jar https://api.arzthelfer.com/v1/tasks/<id задачи>
```

После ответа AI скажет примерно:

> Guten Tag, hier ist der virtuelle Telefonassistent der Hausarztpraxis Dr. Sommer. Ich bin ein KI-Assistent. Spreche ich mit Max Mustermann?

Попробуйте разные ответы: «Ja, ich komme», «Nein, da kann ich nicht», «Können Sie mich später zurückrufen?», «Ich habe eine Frage zu meinem Befund», «Falsche Nummer», «Ich verstehe kein Deutsch», «Bitte rufen Sie mich nicht mehr an». Не взяли трубку: через 30 минут будет повтор, после 3 попыток задача уйдёт сотруднику.

Сценарий «сообщение» (`message`): AI уточняет имя собеседника и только после подтверждения произносит текст из поля `message` задачи почти дословно.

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
| `language_barrier` | Собеседник не понимает по-немецки: AI сказал одну фразу на его языке, что практика перезвонит, детали не раскрывал |
| `do_not_call` | Просит больше не звонить: согласие отозвано автоматически, другие задачи отменены |
| `other` | Другое, см. `summary` |
| `message_delivered` | Сценарий «сообщение»: сообщение передано |
| `no_answer` / `busy` / `failed` | Не дозвонились (ставит система, будет повтор) |
| `no_result` | Разговор оборвался до результата (ставит система, будет повтор) |
| `no_consent` / `number_not_allowed` | Звонок не сделан: нет согласия или номер не в `ALLOWED_NUMBERS` |

Что происходит с задачей после каждого результата, описано в [docs/business-logic.md](docs/business-logic.md).

## Если что-то не работает

| Симптом | Что проверить |
|---|---|
| Задача сразу `failed` с причиной `number_not_allowed` | Номер не разрешён: `admin allow-number -phone +49...` (сразу) или `ALLOWED_NUMBERS` в `.env` (после правки: `up -d` заново) |
| Задача `pending`, звонка нет | Сейчас вне окна звонков (8–20 по Берлину, не воскресенье/праздник): `next_attempt_at` показывает, когда будет звонок. Логи: `logs worker scheduler` |
| В логах worker `dial failed` с Twilio 21210 / 21212 | `TWILIO_FROM_NUMBER` не подтверждён как Verified Caller ID |
| Ошибка Twilio 13227 / 21215 | Германия не включена в Geo permissions |
| Слышно «… is not available on trial accounts» | Аккаунт Twilio ещё в триале, нужен Upgrade |
| Телефон звонит, после ответа тишина и сброс | В логах нет `call accepted`: проверьте вебхук OpenAI (URL, событие `realtime.call.incoming`, секрет) и что API-ключ из того же проекта. Также смотрите Twilio Console → Monitor → Call logs → SIP-ветку. Можно попробовать `TWILIO_SIP_EDGE=` (пусто) |
| `https://call.tyeca.dev/healthz` даёт 502 | Контейнер не запущен или слушает другой порт: `curl http://127.0.0.1:8090/healthz` на сервере и логи api |
| `healthz` открывает чужой сайт или certbot не проходит проверку | В `listen` блока стоит не тот IP: он должен совпадать с IP других сайтов на порту 80 |
| После ответа гудки, в логах `accept: HTTP 503` | Проверьте, что `TWILIO_SIP_SECURE=false` (SRTP — вероятная причина 503: в инструкциях Twilio для OpenAI используется только TLS). `OPENAI_SIP_HOST=sip-eu…` без EU data residency у проекта (вероятная причина): поставьте `sip.api.openai.com`. Если 503 остаётся, проверьте баланс OpenAI и пришлите `x-request-id` из лога |
| В логах `bad signature` | `PUBLIC_BASE_URL` должен в точности совпадать с адресом, который знают Twilio и OpenAI (https, без слеша в конце); `OPENAI_WEBHOOK_SECRET` от того же вебхука |

Логи: `sudo docker compose -f deploy/docker-compose.nginx.yml logs -f api worker scheduler`. Там видно набор номера (`call placed`), результат (`outcome saved`, `call attempt finished`) и статусы Twilio. Реплики AI и собеседника (`assistant said`, `patient said`) пишутся в лог, только если в `.env` стоит `LOG_CALL_CONTENT=true`: это удобно на тестах, но в продакшене расшифровки с медицинскими данными не должны попадать в логи. Полная расшифровка хранится зашифрованной в базе и видна в панели (`GET /v1/calls/<id>`).
Реплики собеседника тоже попадают в лог (`patient said`) и в `transcript`: по умолчанию их расшифровывает `gpt-transcribe`. Выключить можно через `OPENAI_TRANSCRIPTION_MODEL=off`.

## Структура репозитория

```
apps/
  api/        HTTP-сервис: API /v1 для панели + вебхуки Twilio и OpenAI, ведёт живые разговоры
  worker/     берёт задачи из очереди, проверяет правила и набирает номер
  scheduler/  находит задачи, которым пора звонить, ставит их в очередь, возвращает зависшие
  migrate/    применяет миграции базы данных (запускается один раз на релиз)
  admin/      создание практик, пользователей и тестировщиков, разрешённые номера, демо-данные
  web/        веб-панель практики (React + TypeScript + Vite): вход, Dashboard, Aufgaben, Anrufe, Patienten, Szenarien
  site/       публичный сайт arzthelfer.com (DE/EN, тарифы с калькулятором, страница записи), статика без зависимостей
  booking/    запись на ознакомительный звонок с сайта (свободные слоты, брони, письма с .ics)
internal/
  platform/   общая основа всех сервисов
    app/ env/ logging/ telemetry/ health/ httpserver/
    database/   пул PostgreSQL, транзакции с изоляцией практик, миграции (migrations/*.sql)
    fieldcrypto/ шифрование полей (AES-256-GCM) и слепой индекс для поиска
    httpjson/   формат JSON-ответов и ошибок API, пагинация
    queue/      надёжная очередь на Redis Streams
    redisclient/
  config/     настройки звонков (Twilio, OpenAI, правила)
  modules/
    auth/             вход сотрудников, сессии, CSRF, роли, журнал аудита
    tenants/          практика, /v1/me, создание практик и пользователей
    patients/         пациенты (имя и телефон зашифрованы), согласия и их история
    scenarios/        сценарии звонков, исходы, настройки повторов
    tasks/            задачи и попытки звонков: правила, окно звонков, повторы, API, dashboard
    calls/            живой разговор: тексты сценариев для AI, вебхуки, sideband
    telephony/twilio/ voiceai/openai/
deploy/
  Dockerfile                 Go-сервисы (APP=api|worker|scheduler|migrate|admin|booking), distroless, без root
  Dockerfile.web             веб-панель на nginx без root
  Dockerfile.site            публичный сайт на nginx без root
  docker-compose.nginx.yml   VPS вариант А (ваш сервер): PostgreSQL, Redis, api, worker, scheduler, web, site, booking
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

## Что дальше

Веб-панель на настоящем API (этап 4), затем SaaS-функции: тарифы, учёт минут, оплата, приглашение сотрудников (этап 5). Перед реальными пациентами: EU-провайдеры (OpenAI EU residency или Azure, телефония в ЕС), хостинг с C5, бэкапы базы с шифрованием.

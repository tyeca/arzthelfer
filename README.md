# Arzthelfer AI

Der intelligente Telefonassistent für Arztpraxen.

Сейчас в репозитории **этап 2: первый AI-звонок**. Сервис звонит на немецкий номер, AI-ассистент по-немецки напоминает о приёме, понимает ответ и сохраняет структурированный результат (подтвердил / не придёт / перенос / перезвонить / нужен сотрудник). Базы данных, очередей и веб-интерфейса пока нет: это следующие этапы.

> Архитектура продакшена, безопасность, право и стоимость: [docs/production-architecture.md](docs/production-architecture.md).

## Как это работает

```
curl POST /api/calls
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
   - URL: `https://call.tyeca.dev/webhooks/openai`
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

curl -s -X POST https://call.tyeca.dev/api/calls \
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
curl -s https://call.tyeca.dev/api/calls/<id> -H "Authorization: Bearer $TOKEN"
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
curl -s -X POST https://call.tyeca.dev/api/calls \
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

Логи: `sudo docker compose -f deploy/docker-compose.nginx.yml logs -f api`. Там видно каждую реплику AI (`assistant said`), результат (`outcome saved`) и статусы Twilio.
Реплики собеседника тоже попадают в лог (`patient said`) и в `transcript`: по умолчанию их расшифровывает `gpt-transcribe`. Выключить можно через `OPENAI_TRANSCRIPTION_MODEL=off`.

## Структура репозитория

```
apps/
  api/            HTTP-сервис: API звонков + вебхуки Twilio и OpenAI (работает)
  worker/         зарезервировано: обработка очереди звонков (этап 3)
  scheduler/      зарезервировано: планировщик и повторные попытки (этап 3)
  web/            зарезервировано: веб-панель React/TS (этап 4)
internal/
  config/         загрузка настроек из переменных окружения
  modules/
    calls/        сценарий напоминания, жизненный цикл звонка, результаты
    telephony/twilio/   Calls API, TwiML, проверка подписи Twilio
    voiceai/openai/     accept/reject/hangup, sideband WebSocket, проверка подписи вебхука
    tenants/ patients/ tasks/ scenarios/   зарезервировано (этапы 3–5)
deploy/
  Dockerfile.api
  docker-compose.yml        вариант Б: Traefik (HTTPS) + api
  docker-compose.nginx.yml  вариант А: только api на 127.0.0.1:8090
  nginx/                    конфиги nginx для call.tyeca.dev
```

Локальная проверка: `go test ./...` (нужен Go 1.26).

## Правовое (кратко, для тестового этапа)

- Только свои номера и добровольцы с явного согласия, без реальных данных пациентов.
- Перед работой с настоящими практиками понадобятся: договоры AVV (DSGVO ст. 28) с Twilio и OpenAI, решение по EU data residency, правовая оценка §203 StGB и согласия пациентов на звонки (§7 UWG), а также уведомление о записи и обработке разговоров.

## Что дальше (этап 3)

PostgreSQL вместо памяти и файла, мультитенантность, очередь и планировщик звонков, повторные попытки, настраиваемые сценарии, затем веб-панель.

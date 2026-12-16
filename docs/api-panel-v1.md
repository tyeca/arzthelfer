# API v1 для веб-панели практик (контракт)

Черновик контракта между `apps/web` (панель на `app.arzthelfer.com`) и `apps/api`
(`/v1`). TypeScript-типы панели: `apps/web/src/api/types.ts`. Если API меняет
поле, правим оба места в одном PR.

## Общее

- JSON, `snake_case`, время RFC 3339 в UTC, ID — uuid.
- Панель ходит на **тот же origin**: nginx `app.<домен>` проксирует `/v1/` на api.
  CORS не нужен, CSP панели остаётся `connect-src 'self'`.
- Вход: cookie-сессия `__Host-session` (HttpOnly, Secure, SameSite=Strict, Path=/).
  Каждый мутирующий запрос (POST/PATCH/DELETE) несёт заголовок
  `X-Requested-With: arzthelfer` — сервер отклоняет без него (CSRF).
- `401` → панель показывает вход. `403` → нет прав (роль `staff` против `practice_admin`).
- Ошибки: `{"error": {"code": "invalid_phone", "message": "..."}}`.
  Панель понимает и прототипный вид `{"error": "..."}`.
- Списки: `{"items": [...], "next_cursor": "..." | null}`, параметры `?limit=&cursor=`.
- Всё в рамках tenant пользователя из сессии (RLS), tenant_id в запросах не передаётся.

## Auth

| Метод | Путь | Тело / ответ |
|---|---|---|
| POST | `/v1/auth/login` | `{email, password}` → `Me` + cookie. Лимит попыток. |
| POST | `/v1/auth/logout` | → `204` |
| GET | `/v1/me` | → `Me` |

`Me = {user: {id, email, display_name, role: "practice_admin"|"staff"}, tenant: {id, name, timezone, call_window_start: "08:00", call_window_end: "20:00"}}`

## Dashboard

`GET /v1/dashboard` → `{calls_today, scheduled, completed, failed, needs_staff, recent_calls: CallSummary[], staff_queue: Task[]}`

«Сегодня» — по часовому поясу практики.

## Patienten

- `GET /v1/patients?query=` — поиск по имени (после расшифровки) или точному номеру (blind index).
- `POST /v1/patients` `{full_name, phone, preferred_language, call_consent, external_ref?}` → `Patient`
- `PATCH /v1/patients/{id}` — любые поля из POST. `DELETE /v1/patients/{id}` → `204`.

`Patient = {id, full_name, phone (E.164), preferred_language, call_consent: "unknown"|"granted"|"revoked", call_consent_at, external_ref, created_at}`

## Szenarien

- `GET /v1/scenarios`, `GET /v1/scenarios/{id}`
- `PATCH /v1/scenarios/{id}` `{active}` (только `practice_admin`)

`Scenario = {id, key, version, name, kind: "reminder"|"confirmation"|"cancellation"|"callback"|"message", active, definition: {goal, greeting, questions: string[], handoff, allowed_outcomes: string[]}, updated_at}`

## Aufgaben (call_tasks)

- `GET /v1/tasks?status=&needs_staff=true`
- `POST /v1/tasks` (заголовок `Idempotency-Key`) `{patient_id, scenario_id, appointment_at?, scheduled_at, max_attempts?, message?}` → `Task`.
  `422`, если у пациента нет согласия (`call_consent != granted`) или время вне окна звонков.
- `POST /v1/tasks/{id}/cancel` → `Task`
- `POST /v1/tasks/{id}/resolve` — сотрудник обработал случай (`needs_staff=false`) → `Task`

`Task = {id, patient: {id, full_name}, scenario: {id, name, kind}, status: "pending"|"queued"|"in_progress"|"completed"|"failed"|"cancelled", appointment_at, scheduled_at, next_attempt_at, attempts, max_attempts, outcome, needs_staff, created_at}`

## Anrufe (call_attempts)

- `GET /v1/calls?outcome=&task_id=` → `CallSummary[]`
- `GET /v1/calls/{id}` → `CallDetail`

`CallSummary = {id, task_id, attempt_no, patient: {id, full_name}, scenario: {id, name, kind}, status, outcome, patient_verified, summary, started_at, answered_at, ended_at, duration_seconds}`

`CallDetail = CallSummary + {callback_wish, transcript: [{role: "assistant"|"patient", text, at}]}`

Значения `status`/`outcome` — как в миграции `00001_foundation.sql` и `internal/modules/calls/model.go`.

## Прототипный API

Прототипные `POST/GET /v1/calls` с `Authorization: Bearer` конфликтуют с `/v1/calls`
панели. Предложение: перенести их на `/v1/admin/calls`.

## Демо-режим панели

Пока API не готов, панель собирается с `VITE_API_MODE=demo` и работает на
выдуманных данных в браузере (`apps/web/src/api/demo.ts`), без запросов к серверу.

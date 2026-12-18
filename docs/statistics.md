# Статистика

Статистика доступна на странице `/statistics` с вкладками (query-параметр
`tab`):

- `tab=tickets` — агрегаты по заявкам (вкладка «Заявки», по умолчанию);
- `tab=equipment` — агрегаты по оборудованию;
- `tab=licenses` — агрегаты по лицензиям.

Вкладки `equipment` и `licenses` видны только пользователю с
`getCurrentCapabilities.isRealmAdmin`. Пока capabilities не загружены,
вкладка из URL не применяется: открывается «Заявки» без запросов к новым
эндпоинтам.

## Эндпоинты

Все эндпоинты статистики требуют аутентификации. Эндпоинты тикетов
(/tickets, /tickets/list, /kpi/tickets) также требуют права чтения тикетов
(Casbin). Эндпоинты оборудования и лицензий регистрируются вне тикетной
Casbin-группы; право проверяет сервис: только начальник запрошенного реалма
(`IsRealmSupervisor`), иначе 403.

Общий параметр: реалм берётся из контекста (realm из URL/контекста
запроса), `siteId` — опционально (одиночный uuid).

«Сегодня» вычисляется одной функцией `dateutil.Today` в часовом поясе
организации (`tickets.working_hours.timezone`). Пустой или битый пояс —
UTC, причина фиксируется в лог.

## Оборудование: `GET /api/statistics/equipment`, `GET /api/statistics/equipment/list`

`GET /api/statistics/equipment` — агрегаты:

```json
{
  "total": 10,
  "byStatus": [{"id": "in_use", "name": "В эксплуатации", "count": 3}],
  "byType": [{"id": "<uuid>|none", "name": "...", "count": 1}],
  "bySite": [{"id": "<uuid>|none", "name": "...", "count": 1}],
  "byResponsible": [{"id": "...", "name": "...", "count": 1}],
  "byAge": [{"id": "Не указан|До 1 года|1-3 года|3-5 лет|Больше 5 лет", "name": "...", "count": 1}],
  "warrantySoon": 2,
  "warrantyNotSpecified": 4
}
```

- `written_off` исключён; количественный учёт (`quantity_tracked`) не
  учитывается (на вкладке есть подпись); из пяти статусов (`in_use`,
  `in_stock`, `repair`, `defective`, `reserved`) сумма даёт `total`.
- Гарантия: N — `today <= warranty_until <= today+90`; M — `warranty_until IS NULL`.
  Записи этих значений доступны через список: `GET /api/statistics/equipment/list?dim=warranty&id=soon|none`.
- Подписи статусов — канонические из `EQUIPMENT_STATUS_MAP` на фронте
  («На складе», «В эксплуатации», «В ремонте», «Дефектное», «Зарезервировано»).
- Разрезы: статус, тип (у комплектов без типа — «Комплект»), площадка
  («Без площадки» при `site_id IS NULL`), ответственный («Без ответственного»
  при пустого держателя; в ответе — только топ-10 по количеству), возраст
  от `commissioned_at`.

`GET /api/statistics/equipment/list` — drill-down: фильтр `dim`/`id`
(`status|type|site|responsible|age|warranty`), постраничность `limit`/`offset`.
`dim=site`, `dim=responsible`, `dim=type` принимают id uuid или `none`
(для ответственного id — ФИО либо `none`); `dim=warranty` — `soon|none`;
`dim=age` — ключ корзины.

## Лицензии: `GET /api/statistics/licenses`, `GET /api/statistics/licenses/list`

`GET /api/statistics/licenses`:

```json
{
  "total": 5,
  "expired": 1,
  "expiring30": 1,
  "expiring90": 2,
  "perpetual": 1,
  "pending": 1,
  "usedSeats": 9,
  "freeSeats": 8,
  "byStatus": [{"id": "expired", "name": "Истекла", "count": 1}],
  "byCategory": [{"id": "<uuid>|none", "name": "...", "count": 1}],
  "bySite": [{"id": "<uuid>|none", "name": "...", "count": 1}],
  "byName": [{"id": "<название лицензии>", "name": "...", "count": 1}],
  "forecast": [{"month": "2026-12", "count": 1}, {"month": "2027-01", "count": 0}]
}
```

- Статус по `LicenseStatusOf` (`expired|expiring|active|perpetual|pending`).
- `expiring90` включает `expiring30`; оба считаются для не истёкших
  (`today <= expires_at <= today+90`).
- Места: не истёкшие лицензии с лимитом (`total_seats > 0`), включая не
  активированные (pending): их свободные места станут доступны после
  активации, без них свободная ёмкость занижалась бы (риск лишней закупки).
  Истёкшие исключены. Занято = сумма открытых выдач, свободно =
  Σ max(total−used, 0).
- Бракованные лицензии (`is_defective` — не активируются у вендора) в
  агрегаты не входят вообще: не в Total, не в разрезах, не в местах и не в
  прогнозе. Отдаются отдельным счётчиком `defective` и списком
  `dim=status&id=defective`.
- Разрез по названию группирует одноимённые лицензии: `id` строки — название,
  drill-down `dim=name&id=<название>` (uuid тоже принимается).
- Прогноз — 12 календарных месяцев, начиная с текущего; в текущем месяце
  только `expires_at >= today`; пустые месяцы — count 0. Столбец кликабелен:
  drill-down `dim=expireMonth&id=YYYY-MM` (те же правила месяца).

`GET /api/statistics/licenses/list` — drill-down: `dim`/`id`
(`status|category|site|name|seat`), `seat` — `occupied|free` (только
лицензии, учитываемые в местах: не истёкшие с лимитом, включая pending).
Карточка «истекают в 90 дней» — `dim=status&id=expiring90` (окно 90 дней;
остальные статусы — по `LicenseStatusOf`).

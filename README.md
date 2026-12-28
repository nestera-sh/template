# Trip Service

Сервис управления поездками **TripGo**.

**Лабораторные работы № 1–4.**

## Требования

- Go 1.26+
- Docker
- `tripgoctl`
- `psql` (опционально)
- `protoc` (для кодогенерации)

## Запуск

### 1. Поднять локальное окружение

```bash
cp environment.toml .
tripgoctl cluster start
tripgoctl environment start
```

### 2. Накатить миграции

```bash
make migrate
```

### 3. Запустить сервис

```bash
make run
```

### 4. Проверить работоспособность

```bash
curl -i localhost:8080/health
curl -i localhost:8080/ready
```

## Переменные окружения

Настройки сервиса задаются через переменные окружения.

| Переменная | Описание |
|---|---|
| `HTTP_ADDR` | Адрес HTTP-сервера |
| `GRPC_ADDR` | Адрес gRPC-сервера |
| `DATABASE_URL` | Подключение к PostgreSQL |
| `SHUTDOWN_TIMEOUT` | Таймаут graceful shutdown |
| `PUSH_GRPC_ADDR` | Адрес Push Service (gRPC) |
| `PUSH_REQUEST_TIMEOUT` | Таймаут запроса в Push Service |
| `POSITION_CHECK_INTERVAL` | Интервал проверки устаревших поездок |
| `POSITION_STALE_AFTER` | Время устаревания поездки |
| `POSITION_WORKERS` | Количество фоновых workers |
| `BROKER_BROKERS` | Адреса брокеров Kafka |
| `TRIP_EVENTS_TOPIC` | Топик для публикации событий |
| `TRIP_COMMANDS_TOPIC` | Топик для чтения команд |
| `TRIP_COMMANDS_DLQ_TOPIC` | Топик Dead Letter Queue |
| `CONSUMER_GROUP` | Consumer Group для Kafka |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Адрес OTel Collector |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | Протокол экспорта телеметрии |

## gRPC

Сервис предоставляет те же операции через gRPC (порт `GRPC_ADDR`, по умолчанию `9091`).

- Используются те же usecase, что и для HTTP.
- Бизнес-логика не дублируется.
- Конвертация proto в доменную модель вынесена в `internal/grpc/trip/server.go`.
- Подключены interceptors для recover и логирования.
- Включён reflection.
- При остановке сервиса используется `GracefulStop`.

### gRPC-методы

| Метод | Назначение |
|---|---|
| `CreateTrip` | Создать поездку |
| `GetTrip` | Получить поездку |
| `FinishTrip` | Завершить поездку |
| `AddPosition` | Сохранить координату |
| `ListPositions` | Получить маршрут |

### Маппинг ошибок

| Ошибка | gRPC Status |
|---|---|
| Валидация | `INVALID_ARGUMENT` |
| `ErrTripNotFound` | `NOT_FOUND` |
| `ErrTripCompleted` | `FAILED_PRECONDITION` |
| `ErrDriverBusy` | `ALREADY_EXISTS` |
| Прочие ошибки | `INTERNAL` |

## События и Kafka

Используются три Kafka-топика:

| Топик | Назначение |
|---|---|
| `trip.events.v1` | Публикация событий сервисом, чтение внешними потребителями |
| `trip.commands.v1` | Получение команд сервисом |
| `trip.commands.v1.dlq` | Хранение необработанных команд (Dead Letter Queue) |

Основные сообщения:

- `TripCompletedEvent` — событие завершения поездки.
- `CreateTripCommand` — команда создания поездки.

Для команд используется ключ `driver_id`: сообщения одного водителя попадают в одну партицию и обрабатываются по порядку.

### Producer

При завершении поездки сервис публикует событие `TripCompletedEvent`.

Параметры публикации:

- Формат сообщения: JSON.
- Ключ: `trip_id`.
- Заголовки:
  - `event_type=trip.completed`;
  - `event_id`;
  - `content-type=application/json`.



Публикация выполняется асинхронно в горутине после коммита транзакции завершения поездки. Если процесс завершится в этот момент, событие может не попасть в Kafka.



### Consumer

Consumer читает команды из `trip.commands.v1` с группой `trip-service`.

Особенности обработки:

- Оффсет коммитится вручную только после успешной обработки сообщения.
- Реализована идемпотентность через таблицу `processed_commands` (Inbox).
- Вставка `command_id` и создание поездки выполняются в одной транзакции.
- Если команда уже обработана, повторное создание поездки не происходит, увеличивается метрика `duplicate`.
- При остановке сервиса Consumer завершает обработку текущего сообщения.

### Dead Letter Queue (DLQ)

Если команду не удаётся обработать (некорректный JSON, занятый водитель, ошибка БД), она отправляется в `trip.commands.v1.dlq`.

Сообщение передаётся без изменения содержимого с дополнительными заголовками:

| Заголовок | Описание |
|---|---|
| `dlq.reason` | Причина отправки в DLQ |
| `dlq.error` | Текст ошибки |
| `dlq.original_topic` | Исходный топик |
| `dlq.original_offset` | Исходный offset |
| `dlq.occurred_at` | Время возникновения ошибки |

Особенности:

- Отправка в DLQ логируется на уровне `Error`.
- После отправки сообщения в DLQ оффсет исходного топика коммитится.
- Партиция не блокируется из-за необрабатываемых сообщений.

## Тесты

Unit-тесты:

```bash
make test
```

Интеграционные тесты:

```bash
make test-integration
```

Проверка линтером:

```bash
make lint
```

## Что сделано в этой работе

- Реализован gRPC-сервер с пятью методами.
- Push Service переведён с HTTP на gRPC без изменения интерфейса.
- Реализован Producer для публикации `TripCompletedEvent`.
- Реализован Consumer для обработки команд из Kafka.
- Добавлена идемпотентность через таблицу `processed_commands`.
- Реализована Dead Letter Queue для необрабатываемых сообщений.
- Добавлены метрики публикации и обработки сообщений Kafka.
- Настроен graceful shutdown Consumer и gRPC-сервера.

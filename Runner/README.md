# Runner

Первый сценарий Runner проверяет управление ВМ на двух уровнях. Go-процесс
запускает `worker` и `checker` через libvirt Linux-хоста. Внутри `worker`
контейнер через сокет гостевого libvirt создаёт вложенную ВМ, проверяет её
загрузку с KVM по маркеру в последовательной консоли и удаляет её.
`checker` обращается к тестовому HTTP-сервису по имени `worker`.

## Структура Go-кода

`cmd/main.go` запускает приложение из `internal/app`. Пакет `internal/controller`
обрабатывает команды и выводит результаты, `internal/service` выполняет
сценарии, `internal/repo` хранит контрольные точки, а `internal/vm` работает
с libvirt, дисками и SSH. Модели результата и контрольной точки находятся в
`internal/domain`, пути и образ по умолчанию — в `internal/config`.
Диагностические скрипты находятся в `internal/vm/smoke`.

Локальная сборка из каталога `Runner`

```bash
go build -o ./bin/runner ./cmd
go test ./...
```

## Запуск

Нужен Linux x86_64 с Docker Compose, работающим системным libvirt в
`/run/libvirt` и включённым nested KVM. На Intel и AMD состояние можно проверить
в `/sys/module/kvm_intel/parameters/nested` или
`/sys/module/kvm_amd/parameters/nested`. Если хост сам виртуальный, его
гипервизор должен передать VMX или SVM. Для теста нужны примерно 3 ГиБ доступной
памяти и свободное место под образ, временные диски и Docker-слои.

Положите в `Common/Images` автономный образ Ubuntu x86_64 с cloud-init,
NoCloud и OpenSSH Server, например `resolute-server-cloudimg-amd64.img`.
Поддерживаются raw и qcow2. Во время подготовки `worker` скачивает APT-пакеты
и базовый образ для тестового контейнера. Для этого Runner подключает временную
NAT-сеть и удаляет её перед проверкой. Сеть пары использует
`192.168.243.0/24`, временная сеть подготовки — `192.168.244.0/24`.
Эти подсети должны быть свободны на целевом хосте.

Из корня репозитория запустите:

```bash
docker compose --profile kvm run --build --rm runner smoke
```

Для другого образа или лимита передайте параметры:

```bash
docker compose --profile kvm run --rm runner smoke -image ubuntu-cloud.img -timeout 20m
```

Runner использует хостовую сеть для служебного SSH с проверкой ключей гостевых
ВМ. Сокеты хостового libvirt монтируются в контейнер Runner. Сокет, который
монтируется в тестовый контейнер, создаётся libvirt **внутри `worker`**.
Внешние домены можно увидеть во время прогона командой
`virsh -c qemu:///system list --all`. Один хост поддерживает один экземпляр
этого сценария одновременно.

## Подготовка контрольных точек

`prepare` обновляет Ubuntu, устанавливает Docker Compose, libvirt, QEMU и
указанные APT-пакеты в `worker`. Затем Runner штатно выключает ВМ и фиксирует
её диск. На его основе Runner запускает `checker`, выполняет `setup.sh` под
`sudo` внутри ВМ и штатно выключает её. Во время подготовки обе роли по очереди
используют временную NAT-сеть для установки зависимостей.

Команда подготовки из корня репозитория

```bash
docker compose --profile kvm run --build -T --rm runner prepare \
  -id cloud-maker -version 1 -image resolute-server-cloudimg-amd64.img \
  -packages make,git -setup-script - < setup.sh
```

`-setup-script -` читает файл из stdin. Можно также передать путь к файлу,
доступному в контейнере. Параметры `-packages` и `-setup-script` можно опустить.
Скрипт исполняется с помощью Bash. `-timeout` задаёт общий лимит подготовки
обеих точек, по умолчанию 25 минут.

Готовая пара публикуется в
`/var/lib/libvirt/images/classroom-runner/checkpoints/<id>/v<version>`.
Runner делает диски доступными только для чтения. Готовая версия сохраняется
до удаления администратором. Для новой подготовки нужно указать новую
версию либо повторить ранее неудавшуюся. Во время подготовки Runner передаёт
`preparing`, `worker_ready`, `checker_ready` и `ready` в JSON-событиях в `stderr`.

## Проверка готовой пары

```bash
docker compose --profile kvm run --rm runner smoke -id cloud-maker -version 1
```

Каждый запуск получает новые временные диски и ключи SSH. Smoke-сценарий
создаёт файл `/var/lib/classroom-runner-smoke-attempt` в каждой ВМ после
проверки его отсутствия. Два запуска подряд проверяют, что этот файл не
переносится в следующую попытку. Если `setup.sh` создаёт контрольный файл,
можно добавить `-expect-checker-file /var/lib/checker-ready`. Тогда Runner
также проверит, что этот файл есть в `checker` и отсутствует в `worker`.

## Результаты и очистка

Runner пишет прогресс в `stderr`, а итог — одной JSON-строкой в `stdout`.

| `verdict` | Код процесса | Значение |
| --- | --- | --- |
| `OK` | `0` | Сценарий прошёл, временные ресурсы удалены |
| `RE` | `1` | Сбой, подробности в `stage`, `reason` и `message` |
| `TL` | `124` | Истёк общий лимит времени |

Ненулевой выход `setup.sh` даёт `RE` с `reason=SETUP_FAILED`. Если подготовка
завершилась ошибкой или вышла за лимит, новая версия недоступна для запуска.

Runner удаляет временные диски после остановки доменов и сетей данного прогона.
При истечении времени и при `SIGTERM` очистка выполняется со своим лимитом.
Если libvirt недоступен во время очистки, Runner сохраняет каталог прогона
и сообщает его путь. UUID ресурсов указаны в XML-файлах этого каталога.

## Проверка решения из GitHub

Для проверки из Classroom запустите весь стек на Ubuntu командой
`docker compose --profile kvm up -d --build`. Tasks сохраняет работы в
PostgreSQL, а `runner serve` забирает их и отправляет статусы через общий
Unix-сокет. Если Runner перезапустился во время работы, Tasks снимает
просроченную аренду и показывает ошибку вместо бесконечной проверки.

Подготовьте контрольную точку с пакетом `make`, затем укажите репозиторий и
проверочный скрипт. Пример для Cloud Maker использует внутренний адрес
`http://worker` и регистрирует заранее переданный образ вложенной ВМ.
Сборке этого репозитория нужен доступ к Ubuntu APT по адресам, указанным
в его Dockerfile или базовом образе.

```bash
docker compose --profile kvm run --build -T --rm runner run \
  -id cloud-maker -version 1 \
  -repository https://github.com/XpozitiveZ/clouds-vms \
  -network nat -worker-image resolute-server-cloudimg-amd64.img \
  -check-script - < Runner/examples/cloud-maker/check.py.example
```

Runner скачивает один коммит публичного GitHub-репозитория. Можно передать
точный `-revision` из 40 шестнадцатеричных символов. Без него Runner один раз
получает `HEAD` и записывает SHA в `revision`. `-env-file` позволяет передать
содержимое `.env` размером до 16 КиБ. `-worker-image` передаёт образ из
`Common/Images` в `/var/lib/libvirt/images/clouds/images` внутри `worker`.

В `isolated` доступна сеть пары. `nat` добавляет исходящий IPv4 по маршрутам
хоста для публичных адресов. Runner применяет собственные правила `nftables`
к мостам данного прогона и ограничивает доступ к хосту и локальным сетям.
Для этого контейнер Runner получает `NET_ADMIN`. Скачивание выполняется
до запуска ВМ и работает с обоими профилями.

`worker` получает файлы коммита и запускает `make start`. `checker` запускает
Python-скрипт с `LAB_WORKER_HOST=worker`. Когда `make start` вернёт `0`, Runner
создаст файл по пути `LAB_START_FILE` внутри `checker`. Скрипт может проверять
доступность решения с момента запуска, а `ready` и результаты выводит только
после появления этого файла. Для диагностики скрипт может писать в `stderr`.

Протокол скрипта в `stdout` использует одну строку JSON на событие

```jsonl
{"event":"ready"}
{"event":"test","number":1,"total":2}
{"event":"test","number":2,"total":2}
{"event":"result","score":4,"max_score":20}
```

Скрипт должен завершиться с кодом `0` после результата. Runner передаёт
`loading`, `starting` и `checking` как JSON-события в `stderr` и пишет итог
в `stdout`. `OK` может содержать `score: 0`. Например, ненулевой выход
`make start` даёт `RE` с `START_FAILED`, ошибка проверяющего скрипта — `RE`
с `CHECKER_ERROR`, общий лимит даёт `TL`. Runner освобождает обе ВМ и ресурсы
попытки, используя отдельный лимит очистки.

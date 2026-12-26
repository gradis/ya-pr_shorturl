# go-musthave-shortener-tpl

Шаблон репозитория для трека «Сервис сокращения URL».

## Начало работы

1. Склонируйте репозиторий в любую подходящую директорию на вашем компьютере.
2. В корне репозитория выполните команду `go mod init <name>` (где `<name>` — адрес вашего репозитория на GitHub без префикса `https://`) для создания модуля.

## Обновление шаблона

Чтобы иметь возможность получать обновления автотестов и других частей шаблона, выполните команду:

```
git remote add -m v2 template https://github.com/Yandex-Practicum/go-musthave-shortener-tpl.git
```

Для обновления кода автотестов выполните команду:

```
git fetch template && git checkout template/v2 .github
```

Затем добавьте полученные изменения в свой репозиторий.

## Запуск автотестов

Для успешного запуска автотестов называйте ветки `iter<number>`, где `<number>` — порядковый номер инкремента. Например, в ветке с названием `iter4` запустятся автотесты для инкрементов с первого по четвёртый.

При мёрже ветки с инкрементом в основную ветку `main` будут запускаться все автотесты.

Подробнее про локальный и автоматический запуск читайте в [README автотестов](https://github.com/Yandex-Practicum/go-autotests).

## Структура проекта

Приведённая в этом репозитории структура проекта является рекомендуемой, но не обязательной.

Это лишь пример организации кода, который поможет вам в реализации сервиса.

При необходимости можно вносить изменения в структуру проекта, использовать любые библиотеки и предпочитаемые структурные паттерны организации кода приложения, например:
- **DDD** (Domain-Driven Design)
- **Clean Architecture**
- **Hexagonal Architecture**
- **Layered Architecture**


## Бенчмарки и профилирование памяти

Замеры выполнены 27.10.2026: Go 1.27.1, macOS darwin/arm64, Apple M3 Pro.
Бенчмарки измеряют генерацию ID, сокращение существующего URL, пакет из 10 URL,
переход по ссылке, получение 100 ссылок пользователя, операции memory repository
и HTTP-хэндлер перехода через Gin. Все бенчмарки проверяют ошибки и используют
непустые данные; в HTTP-бенчмарке измеряются также recorder и запись ответа.

```sh
go test ./... -run '^$' -bench . -benchmem -benchtime=100ms
```

### Воспроизводимая нагрузка

`BenchmarkProfileWorkload` подготавливает 1000 оригинальных URL со строками запросов:
100 принадлежат текущему пользователю, 900 — другому. Одна итерация выполняет
повторное сокращение, batch из 10 уже известных URL, переход и получение списка
из 100 ссылок. Повторные URL позволяют держать размер хранилища постоянным:
сравниваются одни и те же 1000 итераций, а не разные объёмы накопленных записей.
Это нагрузка на сервис и memory repository внутри процесса, без сети и PostgreSQL;
она не измеряет производительность внешней БД, диска или удалённого аудита.

Исходная реализация — коммит `be08668`, к которому до оптимизации добавлены
те же файлы бенчмарков. Профиль `base.pprof` снят **до** изменения рабочего кода,
`result.pprof` — после, с одинаковыми параметрами:

```sh
# На исходной реализации с добавленными бенчмарками:
go test ./internal/service -run '^$' -bench '^BenchmarkProfileWorkload$' \
  -benchtime=1000x -benchmem -memprofilerate=1 \
  -memprofile=profiles/base.pprof -o /tmp/shorturl-iter17-base.test

# После оптимизации:
go test ./internal/service -run '^$' -bench '^BenchmarkProfileWorkload$' \
  -benchtime=1000x -benchmem -memprofilerate=1 \
  -memprofile=profiles/result.pprof -o /tmp/shorturl-iter17-result.test
```

`memprofilerate=1` учитывает каждую аллокацию, но существенно замедляет выполнение.
Поэтому время ниже измерено отдельно, без профилировщика: каждая версия запускалась
три раза с одинаковой командой (меняется только имя бинарного файла):

```sh
/tmp/shorturl-iter17-base.test -test.run '^$' \
  -test.bench 'BenchmarkGenerateID|BenchmarkURLService|BenchmarkProfileWorkload' \
  -test.benchtime=1000x -test.benchmem -test.count=3
```

Приведены медианы; полные результаты сохранены в
[base-bench.txt](profiles/base-bench.txt) и [result-bench.txt](profiles/result-bench.txt).
Время коротких замеров зависит от фоновой нагрузки; B/op и allocs/op показывают
более устойчивое сравнение.

| Операция | ns/op до → после | B/op до → после | allocs/op до → после |
| --- | ---: | ---: | ---: |
| Генерация ID | 1021 → 317 | 392 → 8 | 25 → 1 |
| Повторное сокращение | 1297 → 563 | 600 → 184 | 29 → 3 |
| Batch из 10 | 11442 → 5055 | 8116 → 3312 | 323 → 33 |
| Список из 100 | 14482 → 17169 | 26080 → 12800 | 309 → 102 |
| Смешанная нагрузка | 26289 → 21696 | 34797 → 16296 | 661 → 138 |

### Анализ pprof и оптимизация

Использованы `top`, `list`, `peek`, `web`; `go tool pprof` — поставляемая с Go
версия pprof. Для `web` необходим установленный Graphviz (`dot`).

```sh
go tool pprof -top -alloc_space profiles/base.pprof
go tool pprof -top -alloc_objects profiles/base.pprof
go tool pprof -top -inuse_space profiles/base.pprof
go tool pprof -list 'generateID|GetUserURLs|AddBatchURLs' -alloc_space profiles/base.pprof
go tool pprof -peek generateID -alloc_objects profiles/base.pprof
go tool pprof -web -alloc_space profiles/base.pprof
```

В исходном профиле `MemoryRepository.GetByUserID` занимает 45,67% alloc_space
(15,46 МиБ): постепенное расширение среза выделяло несколько промежуточных массивов.
Теперь записи подсчитываются под тем же RLock, затем выделяется срез точного размера.
Аналогичное изменение внесено в файловое хранилище. Цена — дополнительный проход
по map: список в этом замере стал медленнее примерно на 19%, но объём аллокаций
уменьшился вдвое, а смешанная нагрузка в целом ускорилась.

`GetUserURLs` вместе с вызываемыми функциями занимает 73,49% alloc_space.
Простое соединение строк заменило `fmt.Sprintf` при сборке короткого URL.
В batch удалено создание предварительного ShortURL, который сразу перезаписывался
после сохранения: ответ формируется по ID, реально возвращённым репозиторием.

`peek` и `list` выявили избыточные аллокации в ветке `generateID`,
включая `crypto/rand.Int` и `math/big`. Генератор теперь читает случайные байты
блоком в стековый буфер; значения 248–255 отбрасываются, чтобы остаток по модулю 62
не создавал смещения. Сохранены криптографический источник, длина и алфавит ID.

Визуальный граф показывает основные ветки GetUserURLs → GetByUserID / fmt.Sprintf
и AddBatchURLs → generateID → crypto/rand.Int. Граф разницы сохранён в
[allocations.svg](profiles/allocations.svg), исходные отчёты — в
[base-top.txt](profiles/base-top.txt), [base-list.txt](profiles/base-list.txt),
[base-peek.txt](profiles/base-peek.txt).

Отдельно изучена удерживаемая память (`inuse_space`): около 46,5 КиБ до и 41,5 КиБ
после, преимущественно runtime и инфраструктура теста. По завершении бенчмарка
тестовое хранилище уже освобождено, поэтому этот профиль не показывает размер
живого хранилища работающего сервера. Выигрыш в удерживаемой памяти сервера не
заявляется; основное измеренное улучшение относится к суммарным аллокациям.
Отчёты: [base-inuse.txt](profiles/base-inuse.txt),
[result-inuse.txt](profiles/result-inuse.txt), [diff-inuse.txt](profiles/diff-inuse.txt).

### Сравнение профилей

Выполнена команда из задания через встроенный в Go pprof:

```sh
go tool pprof -top -diff_base=profiles/base.pprof profiles/result.pprof
```

Полученный вывод (в этой версии pprof по умолчанию выбран `alloc_space`):

```text
File: service.test
Type: alloc_space
Time: 2026-10-27 20:23:42 +03
Showing nodes accounting for -18046.97kB, 52.07% of 34655.87kB total
Dropped 80 nodes (cum <= 173.28kB)
      flat  flat%   sum%        cum   cum%
-9828.12kB 28.36% 28.36% -9828.12kB 28.36%  github.com/gradis/ya-pr_shorturl/internal/repository.(*MemoryRepository).GetByUserID
-3781.36kB 10.91% 39.27% -3797.65kB 10.96%  fmt.Sprintf
-3437.36kB  9.92% 49.19% -4125.16kB 11.90%  crypto/rand.Int
 -687.67kB  1.98% 51.17%  -687.67kB  1.98%  math/big.nat.make (inline)
 -312.50kB   0.9% 52.07% -4687.45kB 13.53%  github.com/gradis/ya-pr_shorturl/internal/service.(*URLService).AddBatchURLs
    0.05kB 0.00014% 52.07% -4124.94kB 11.90%  github.com/gradis/ya-pr_shorturl/internal/service.generateID
         0     0% 52.07%  -406.23kB  1.17%  github.com/gradis/ya-pr_shorturl/internal/service.(*URLService).AddURL
         0     0% 52.07% -12969.52kB 37.42%  github.com/gradis/ya-pr_shorturl/internal/service.(*URLService).GetUserURLs
         0     0% 52.07%  -374.98kB  1.08%  github.com/gradis/ya-pr_shorturl/internal/service.(*URLService).saveWithUniqueID
         0     0% 52.07% -18063.21kB 52.12%  github.com/gradis/ya-pr_shorturl/internal/service.BenchmarkProfileWorkload
         0     0% 52.07%  -687.67kB  1.98%  math/big.(*Int).SetUint64 (inline)
         0     0% 52.07%  -687.67kB  1.98%  math/big.nat.setUint64
         0     0% 52.07%  -687.67kB  1.98%  math/big.nat.setWord (inline)
         0     0% 52.07% -18063.10kB 52.12%  testing.(*B).run1.func1
         0     0% 52.07% -18061.44kB 52.12%  testing.(*B).runN
```

Отрицательные значения означают сокращение аллокаций в соответствующих функциях.
Суммарное снижение alloc_space профиля — около 52%; в отдельном бенчмарке смешанной
нагрузки B/op уменьшилось примерно на 53%, число аллокаций — на 79%.
Для явного выбора метрики независимо от версии pprof:

```sh
go tool pprof -top -alloc_space -diff_base=profiles/base.pprof profiles/result.pprof
go tool pprof -top -alloc_objects -diff_base=profiles/base.pprof profiles/result.pprof
go tool pprof -top -inuse_space -diff_base=profiles/base.pprof profiles/result.pprof
```

### Проверка тестов и покрытия

```sh
go test -race ./... -coverpkg=./... -coverprofile=/tmp/shorturl-iter17-coverage.out
go tool cover -func=/tmp/shorturl-iter17-coverage.out
go vet ./...
```

Итог: **63,2% statements** по всему модулю (`-coverpkg=./...`), включая пакеты
без собственных тестов; требование 40% выполнено. Все тесты прошли с `-race`,
`go vet ./...` также завершился успешно. Полный отчёт —
[coverage.txt](profiles/coverage.txt).

Восстановлены регрессионные проверки длины и алфавита ID, batch с новыми и
существующими ссылками, фильтрации ссылок пользователя, независимости возвращаемых
записей и отмены контекста для обоих локальных хранилищ.

## Godoc и примеры эндпоинтов

Основные экспортированные типы, интерфейсы, функции, методы и ошибки описаны
в godoc-комментариях; общие сведения о пакетах находятся в `doc.go`.
Просмотр документации без дополнительных инструментов:

```sh
go doc ./internal/handler URLHandler.RegisterRoutes
go doc -all ./internal/service
go doc -all ./internal/repository
```

В `internal/handler/example_test.go` находятся семь исполняемых примеров:
сокращение текстового и JSON URL, переход, пакетное сокращение, список ссылок
пользователя, асинхронное удаление и проверка `/ping`. Примеры используют настоящий
роутер Gin, сервис, хранилище в памяти и подписанную cookie. Ожидаемый вывод
проверяется стандартными комментариями `Output:`; внешняя БД и запущенный сервер
не требуются.

```sh
go test ./internal/handler -run '^Example' -v
```

Если установлен `godoc`, запустите `godoc -http=localhost:6060` и откройте
`http://localhost:6060/pkg/github.com/gradis/ya-pr_shorturl/internal/handler/?m=all`.
Параметр `m=all` позволяет просматривать пакет из каталога `internal`.

После добавления примеров общее покрытие модуля составляет **64,4% statements**
(проверено с `-coverpkg=./...`). Полный набор тестов с `-race` и `go vet ./...`
проходит; примеры входят в обычный запуск `go test ./...`.

## Статический анализ — инкремент 20

`cmd/staticlint` объединяет 34 стандартные проверки Go, все 95 анализаторов класса
SA закреплённой версии Staticcheck, проверки S1002, ST1005 и QF1001, публичные
`errcheck` и `ineffassign`, а также собственный анализатор `noexit`.
Все проверки включены по умолчанию.

```sh
go run ./cmd/staticlint ./...
```

Для использования в качестве инструмента `go vet`:

```sh
go build -o /tmp/shorturl-staticlint ./cmd/staticlint
go vet -vettool=/tmp/shorturl-staticlint ./...
```

Назначение каждой подключённой проверки, ограничения `noexit`, параметры запуска
и список всех SA-анализаторов описаны в godoc:

```sh
go doc ./cmd/staticlint
go doc ./cmd/staticlint/noexit
go run ./cmd/staticlint help noexit
go test ./cmd/staticlint/...
```

`noexit` запрещает прямой вызов `os.Exit` в `main` пакета `main`, распознаёт
псевдонимы и точечный импорт `os`, не срабатывает на пользовательские методы
`Exit`. Сгенерированные файлы (включая стандартный тестовый main), отдельные
тела замыканий и косвенные вызовы через переменную функции не проверяются.
Диагностики и допустимые случаи проверяются `analysistest` на фикстурах в
`cmd/staticlint/noexit/testdata`.

Для прохождения `errcheck` обработана ошибка закрытия файла аудита; в тестах
ошибки закрытия файлов и gzip-reader приводят к ошибке теста. Ошибки закрытия
read-only HTTP/gzip-потоков и временного пула миграций явно игнорируются
с пояснением. Проверка присваиваний в `_` у `errcheck` по умолчанию отключена;
при необходимости её можно включить флагом `-errcheck.blank`.

Проверено: оба варианта запуска multichecker завершаются без диагностик;
`go test -race ./...` проходит. Общее покрытие модуля с `-coverpkg=./...`
составляет **65,4% statements**, что выше требуемых **55%**:

```sh
go test -race ./... -coverpkg=./... -coverprofile=/tmp/shorturl-iter20-coverage.out
go tool cover -func=/tmp/shorturl-iter20-coverage.out
```

## Генерация Reset — инкремент 21

Добавьте `// generate:reset` перед объявлением структуры и выполните из корня
модуля `go run ./cmd/reset`. Команда собирает методы пакета в `reset.gen.go`.
Пример — `batchShortenRequest` в `internal/handler`. Проверка генератора
и скомпилированного результата — `go test ./cmd/reset`.

Метод сохраняет ёмкость слайсов, очищает карты и сбрасывает значения по
ненулевым указателям. Вложенные структуры без метода Reset остаются без
изменений. Граф указателей при вызове Reset должен быть ациклическим.

## Пул объектов — инкремент 22

`internal/pool.New(func() *T { return new(T) })` создаёт потокобезопасный
пул для типа с методом `Reset()`. Вызов `Get()` выдаёт объект, а `Put(obj)`
вызывает `obj.Reset()` перед возвратом в пул. После возврата объект может
сразу получить другая горутина. Повторное использование конкретного
экземпляра не гарантируется. Проверка — `go test -race ./internal/pool`.

## Сведения о сборке — инкремент 23

При запуске сервер выводит в stdout версию, дату сборки и коммит.
Каждое пропущенное значение отображается как `N/A`. Пример сборки с метаданными:

```sh
go build -ldflags "-X main.buildVersion=v1.0 -X main.buildDate=$(date -u +%F) -X main.buildCommit=$(git rev-parse --short HEAD)" -o cmd/shortener/shortener ./cmd/shortener
```

## HTTPS — инкремент 24

Для подписи cookie нужен непустой секрет. Для локального запуска с HTTPS выполните

```sh
export AUTH_SECRET="$(openssl rand -hex 32)"
go run ./cmd/shortener -s
```

В рабочей среде храните стабильный ключ в менеджере секретов. При смене ключа ранее выданные cookie перестают проходить проверку. Сервис не читает `.env` автоматически.

По умолчанию сервер использует HTTP. Флаг `-s` или `ENABLE_HTTPS=true` включает TLS версии 1.2 и выше. Без явного базового URL схема адреса `localhost:8080` соответствует режиму сервера. Для другого публичного адреса задайте `-b`.

В рабочей среде передайте сертификат и закрытый ключ в формате PEM через `-tls-cert` и `-tls-key` или `TLS_CERT_FILE` и `TLS_KEY_FILE`. Пара обязательна, если задан хотя бы один путь. Без обоих путей сервер в режиме HTTPS создаёт локальный самоподписанный сертификат на 24 часа при каждом запуске. Он подходит только для разработки на localhost и loopback-адресах.

Сервис рассчитывает на прямое TLS-соединение. Cookie получает атрибут `Secure` только при HTTPS-запросе к самому сервису. Заголовок `X-Forwarded-Proto` игнорируется. Если используется обратный прокси, подключайте его к сервису по HTTPS.

## JSON-конфигурация — инкремент 25

Скопируйте [полный пример настроек](config.example.json) и передайте секрет через окружение.

```sh
cp config.example.json config.json
export AUTH_SECRET="$(openssl rand -hex 32)"
go run ./cmd/shortener -c config.json
```

Путь задают флаги `-c`, `-config` либо переменная `CONFIG`. Явные флаги имеют приоритет над переменными окружения, затем идут JSON и значения по умолчанию. Например, `FILE_STORAGE_PATH=` отключает файл из JSON. Пустое значение `ENABLE_HTTPS` недопустимо. Секрет можно также задать через `-auth-secret` или `auth_secret`. Пустой секрет, неизвестные поля, `null` и дополнительные данные после объекта вызывают ошибку запуска.

## Штатная остановка — инкремент 26

Сервер даёт 5 секунд на чтение заголовков, 15 секунд на чтение всего запроса и 30 секунд на запись ответа. Ожидание следующего запроса ограничено 60 секундами.

При получении `SIGTERM`, `SIGINT` или `SIGQUIT` сервер прекращает принимать соединения и ждёт активные запросы до 46 секунд (15 на чтение, 30 на запись и 1 на обнаружение завершения запросов). Затем он принудительно закрывает оставшиеся соединения. Повторный сигнал обрабатывается операционной системой штатно. После остановки HTTP-сервера приложение завершает доставку аудита, обрабатывает очередь удаления и закрывает хранилище. Время очистки ресурсов не входит в эти 46 секунд.

## Внутренняя статистика — инкремент 27

`GET /api/internal/stats` возвращает, например, `{"urls":2,"users":1}`.
Считаются все сохранённые ссылки, включая помеченные удалёнными, и уникальные
непустые идентификаторы владельцев. Подсеть задаётся через `-t 10.0.0.0/8`,
`TRUSTED_SUBNET` или `trusted_subnet` в JSON. Без корректной подсети доступ
закрыт.

При заданной клиентской подсети сервер проверяет единственный адрес из
`X-Real-IP`. Отсутствующий, повторный или некорректный заголовок даёт 403.
На границе сети прокси должен заменять входящий заголовок адресом клиента.
Например, в nginx используйте `proxy_set_header X-Real-IP $remote_addr;`.
Закройте прямой доступ к сервису в обход прокси, иначе клиент сможет подменить адрес.

Для дополнительной проверки непосредственного TCP-соединения задайте
`-trusted-proxy 192.0.2.10/32`, `TRUSTED_PROXY` или `trusted_proxy` в JSON.
Если настройка пустая, источник заголовка проверяет инфраструктура.
При некорректном CIDR или подключении вне указанной подсети прокси сервер вернёт 403.

## gRPC — инкремент 28

HTTP и gRPC используют один адрес `-a`, общую конфигурацию, хранилище
и сервис ссылок. Без TLS доступны HTTP/1.1 и открытый HTTP/2 (h2c).
С `-s` используется TLS с HTTP/2. Контракт — [shortener.proto](api/shortener/shortener.proto).

- `ShortenURL` принимает URL и возвращает короткую ссылку, в том числе при повторе.
- `ExpandURL` принимает короткий идентификатор и возвращает исходный адрес.
- `ListUserURLs` принимает `google.protobuf.Empty` и возвращает ссылки владельца.

В первом вызове без токена сохраните значение `authorization` из заголовков
ответа. Далее передавайте его в metadata под тем же ключом. Сервер также
принимает префикс `Bearer `. Формат подписи совпадает с HTTP-cookie `user_id`.
При ошибке подписи сервер возвращает `Unauthenticated`.

Для обновления сгенерированного кода выполните из корня проекта:

```sh
protoc -I. --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. api/shortener/shortener.proto
go test -race ./api/shortener ./internal/handler
```

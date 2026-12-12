<div align="center">

# be900-go

Go-клиент для протокола LuCI роутера TP-Link Archer BE900 (прошивка SG)

[English](README.md) · **Русский**

[![Go Reference](https://pkg.go.dev/badge/github.com/dmitriy1ebedev/be900-go.svg)](https://pkg.go.dev/github.com/dmitriy1ebedev/be900-go)
[![CI](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml/badge.svg)](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/dmitriy1ebedev/be900-go)](https://goreportcard.com/report/github.com/dmitriy1ebedev/be900-go)
[![Go version](https://img.shields.io/github/go-mod/go-version/dmitriy1ebedev/be900-go)](go.mod)
[![Tag](https://img.shields.io/github/v/tag/dmitriy1ebedev/be900-go)](https://github.com/dmitriy1ebedev/be900-go/tags)
[![License](https://img.shields.io/github/license/dmitriy1ebedev/be900-go)](LICENSE)
![Firmware](https://img.shields.io/badge/firmware-1.3.2%20Build%2020261119%20(SG)-blue)

</div>

Шифрованный вход, подписанные запросы, декодирование ответов и типизированное чтение статуса, клиентов, Wi-Fi-форм и системного журнала роутера.

Модуль — протокольная половина моста BE900, который использует Lane. О хосте он ничего не знает: хранение учётных данных, блокировка сессии, снимки, планы, транзакции и откат остаются на стороне приложения, которое его встраивает.

## Содержание

- [Проверенная прошивка](#проверенная-прошивка)
- [Установка](#установка)
- [Пример только для чтения](#пример-только-для-чтения)
- [Запись](#запись)
- [Защита сессии](#защита-сессии)
- [Маскирование](#маскирование)
- [Тестовый помощник](#тестовый-помощник)
- [Безопасность](#безопасность)
- [История изменений](#история-изменений)
- [Лицензия](#лицензия)

## Проверенная прошивка

Проверена только Archer BE900 **v2**, **1.3.2 Build 20261119** (SG). См. [COMPATIBILITY.md](COMPATIBILITY.md); другие модели и сборки прошивки совместимыми не объявляются.

## Установка

```bash
go get github.com/dmitriy1ebedev/be900-go@v0.1.0
```

## Пример только для чтения

```go
client, err := be900.New(be900.Credentials{
	Host:     "http://10.0.0.1",
	Username: "admin", // необязательно, по умолчанию admin
	Password: os.Getenv("BE900_PASSWORD"),
})
if err != nil {
	return err
}
if err := client.Login(ctx); err != nil {
	return err
}
defer client.Logout(context.Background()) // вход выбивает веб-интерфейс роутера

status, err := client.Status(ctx)    // admin/status?form=all, с маскированием
clients, err := client.Clients(ctx)  // объединённый список, сортировка по MAC
wifi, err := client.WiFi(ctx)        // многодиапазонные формы, с маскированием
log, err := client.Evidence(ctx, 50) // состояние интернета + системный журнал
```

Полная программа — в [examples/readonly](examples/readonly).

## Запись

Чтение (`operation=read|load|loadDevice`) и штатная проверка доступности бэкапа не требуют включения записи. Остальные операции над формами отклоняются с ошибкой `BE900 production writes disabled`, пока вызывающий код не включит запись для сессии:

```go
client.EnableWrites()
_, err := client.Request(ctx, be900.Forms["2g"].Path, url.Values{
	"operation": {"write"},
	"channel":   {"11"},
})
```

> [!WARNING]
> `EnableWrites` — это политика доступа, а не транзакция. Код, который пишет, должен сначала показать изменение владельцу, сделать штатный бэкап, проверить результат чтением и откатить при сбое. Эту цепочку реализует Lane; модуль даёт только протокол.

Вход никогда не повторяется: неудачный вход сообщается один раз, потому что повторные попытки выбивают сессию владельца в браузере и могут заблокировать веб-интерфейс администратора.

## Защита сессии

Роутер допускает одну сессию администратора. Боевой код передаёт `Guard`, чтобы два процесса не могли войти одновременно:

```go
type Guard interface {
	Lock() error
	Unlock()
}

client, _ := be900.New(creds, be900.WithGuard(myFlockGuard))
```

Блокировка удерживается от `Login` до `Logout` и снимается, если вход не удался. Без `Guard` модуль допускает параллельные сессии; на общем хосте так делать не стоит.

## Маскирование

`Status`, `WiFi` и `Evidence` маскируют значения, в имени ключа которых есть `psk`, `wpa_key`, `wep_key`, `password`, `secret`, `token`, `cookie` или `private_key`. `Read` и `Request` возвращают сырые данные для тех, кому нужны дайджесты; перед показом человеку маскируйте их сами.

## Тестовый помощник

`be900test` — точный тестовый двойник: он выполняет настоящий обмен ключами, проверку подписей и шифрования и отдаёт синтетические данные.

```go
server := be900test.New(t)
client, _ := be900.New(be900.Credentials{Host: server.URL, Password: be900test.Password})
```

## Безопасность

О найденной уязвимости сообщайте по инструкции в [SECURITY.md](SECURITY.md).

## История изменений

См. [CHANGELOG.md](CHANGELOG.md).

## Лицензия

[MIT](LICENSE)

Проект независимый и не связан с TP-Link и не одобрен ею. «TP-Link» и «Archer» — товарные знаки их владельцев.

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/tiltozavr2545/Eclipse/internal/tunnel"
)

type sessionError struct {
	message string
	cause   error
}

func (e *sessionError) Error() string { return e.cause.Error() }
func (e *sessionError) Unwrap() error { return e.cause }

func sessionFailure(message string, cause error) error {
	return &sessionError{message, cause}
}

func reportStatus(message string) {
	fmt.Println("STATUS " + message)
}

func reportFailure(err error) {
	var failure *sessionError
	message := "Помощник Eclipse завершился с внутренней ошибкой."
	if errors.As(err, &failure) {
		message = failure.message
	}
	fmt.Println("ERROR " + message)
}

func connectionFailure(err error, host bool) error {
	var message string
	switch {
	case errors.Is(err, tunnel.ErrHostEndpointChanged):
		message = "Внешний адрес или UDP-порт изменился. Создай новое приглашение и отправь его гостю."
	case errors.Is(err, tunnel.ErrInvitationExpired):
		message = "Приглашение истекло: за 5 минут гость не подключился. Создай новый код."
	case errors.Is(err, tunnel.ErrNoPath):
		message = "Ни один UDP-адрес хоста не ответил. Проверь, что хост ждёт гостя, а его сеть и брандмауэр пропускают UDP."
	case errors.Is(err, tunnel.ErrTunnelProbe):
		message = "Прямой UDP-путь найден, но проверка AmneziaWG не прошла. Проверь, что оба клиента открыты и сеть пропускает UDP."
	case addressInUse(err):
		message = "UDP-порт уже занят. Заверши другой сеанс Eclipse и повтори."
	case errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.Errno(10013)):
		message = "Система запретила открыть UDP-сокет. Проверь разрешения Eclipse."
	case noNetworkRoute(err):
		message = "Система не нашла маршрут к UDP-адресу из приглашения. Проверь доступность IPv4 или IPv6 и настройки VPN."
	case host:
		message = "Хост не смог принять гостя или запустить AmneziaWG."
	default:
		message = "Не удалось открыть UDP-сокет или маршрут к адресу из приглашения."
	}
	return sessionFailure(message, err)
}

func endpointFailure(err error) error {
	switch {
	case errors.Is(err, tunnel.ErrGatewayNotPublic):
		return sessionFailure("Роутер сообщил непубличный IPv4, а доступного IPv6 нет. Возможен CGNAT или второй роутер.", err)
	case errors.Is(err, tunnel.ErrNoHostEndpoint):
		return sessionFailure("Публичный адрес не найден, и роутер не выдал UDP-порт через PCP, NAT-PMP или UPnP.", err)
	default:
		return connectionFailure(err, true)
	}
}

func bridgeFailure(err error) error {
	if addressInUse(err) {
		return sessionFailure("Не удалось открыть порты стриминга: один из них уже занят. Заверши другой сеанс Eclipse.", err)
	}
	return sessionFailure("Туннель поднялся, но не удалось открыть локальные порты для стрима.", err)
}

func componentFailure(name, stage string, err error) error {
	var exit *exec.ExitError
	var detail string
	switch {
	case errors.Is(err, os.ErrNotExist):
		detail = "исполняемый файл или рабочая папка отсутствует"
	case errors.Is(err, os.ErrPermission):
		detail = "система запретила запуск"
	case errors.As(err, &exit):
		detail = fmt.Sprintf("процесс завершился с кодом %d", exit.ExitCode())
	default:
		detail = "не удалось запустить процесс"
	}
	return sessionFailure(name+" · "+stage+": "+detail+".", err)
}

func addressInUse(err error) bool {
	// Windows UDP/TCP sockets report WSAEADDRINUSE instead of EADDRINUSE.
	const windowsAddressInUse = syscall.Errno(10048)
	return errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, windowsAddressInUse)
}

func noNetworkRoute(err error) bool {
	const windowsNetworkUnreachable = syscall.Errno(10051)
	const windowsHostUnreachable = syscall.Errno(10065)
	const windowsAddressFamilyUnavailable = syscall.Errno(10047)
	return errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, windowsNetworkUnreachable) ||
		errors.Is(err, windowsHostUnreachable) || errors.Is(err, windowsAddressFamilyUnavailable)
}

func recoveryFailure(err error) error {
	return sessionFailure("Связь не восстановилась: второй клиент не отвечает. Проверь сеть у обоих участников и создай новое приглашение.", err)
}

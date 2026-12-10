package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	sunshineconfig "github.com/tiltozavr2545/Eclipse/internal/sunshine"
)

const (
	windowWidth  = 720
	windowHeight = 410
	canvas       = 0x121923
	slate        = 0x1b2635
	accent       = 0xb4bfff
	ink          = 0xe9edf6
	muted        = 0xaab5c7
	divider      = 0x334155
)

const (
	home = iota
	manual
	settings
	joinForm
)

const (
	navHome = 100 + iota
	navManual
	navSettings
	createInvite
	enterInvite
	copyInvite
	acceptInvite
	backHome
	connectIP
	pairIP
	startSunshine
	startMoonlight
	showSunshineLogin
	stopSession
)

var (
	resolutions = []string{"1280x720", "1920x1080", "2560x1440", "3840x2160"}
	frameRates  = []string{"30", "60", "120"}
	bitrates    = []string{"Авто", "5", "10", "20", "40", "60", "80"}
)

type launcher struct {
	handle                                                        uintptr
	instance                                                      uintptr
	root                                                          string
	dpi                                                           int
	page                                                          int
	font, heading, title, small                                   uintptr
	background, panel, border, button, selected                   uintptr
	groups                                                        [4][]uintptr
	surface                                                       map[uintptr]bool
	textColors                                                    map[uintptr]uint32
	actions                                                       map[int]uintptr
	labels                                                        map[int]string
	status, code, joinCode, firstPair, ip, res, fps, bitrate, app uintptr
	session                                                       *session
	events                                                        chan sessionEvent
	stopping, closing                                             bool
}

var ui launcher

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path, err := os.Executable()
	if err != nil {
		messageBox("Eclipse", "Не удалось определить папку приложения.")
		return
	}
	user32.NewProc("SetProcessDPIAware").Call()
	dpi, _, _ := user32.NewProc("GetDpiForSystem").Call()
	if dpi == 0 {
		dpi = 96
	}
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	ui = launcher{
		root: filepath.Dir(path), dpi: int(dpi), instance: instance,
		surface: make(map[uintptr]bool), actions: make(map[int]uintptr), labels: make(map[int]string),
		textColors: make(map[uintptr]uint32),
		events:     make(chan sessionEvent, 8),
	}
	if !ui.open() {
		messageBox("Eclipse", "Не удалось открыть главное окно.")
	}
}

func (l *launcher) px(dip int) int32 { return int32((dip*l.dpi + 48) / 96) }

func (l *launcher) open() bool {
	l.background, l.panel, l.border = brush(canvas), brush(slate), brush(divider)
	l.button, l.selected = brush(0x303d52), brush(0x414d6b)
	l.font = font(13, 400, l.dpi)
	l.heading = font(24, 600, l.dpi)
	l.title = font(16, 600, l.dpi)
	l.small = font(12, 400, l.dpi)
	defer func() {
		for _, handle := range []uintptr{l.font, l.heading, l.title, l.small, l.background, l.panel, l.border, l.button, l.selected} {
			deleteObject.Call(handle)
		}
	}()

	className := wide("EclipseLauncher")
	icon := loadIcon(filepath.Join(l.root, "eclipse.ico"))
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	class := windowClass{
		proc: syscall.NewCallback(windowProc), instance: l.instance, name: className,
		icon: icon, smallIcon: icon, cursor: cursor, background: l.background,
	}
	class.size = uint32(unsafe.Sizeof(class))
	registered, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	if registered == 0 {
		return false
	}

	const style = 0x00CA0000 // Caption, system menu and minimize button.
	bounds := rect{right: l.px(windowWidth), bottom: l.px(windowHeight)}
	user32.NewProc("AdjustWindowRectExForDpi").Call(uintptr(unsafe.Pointer(&bounds)), style, 0, 0, uintptr(l.dpi))
	title := wide("Eclipse")
	l.handle, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)), style,
		0x80000000, 0x80000000, uintptr(bounds.right-bounds.left), uintptr(bounds.bottom-bounds.top),
		0, 0, l.instance, 0)
	runtime.KeepAlive(className)
	runtime.KeepAlive(title)
	if l.handle == 0 {
		return false
	}
	if attr := windowsDarkMode(); attr != nil {
		dark := uint32(1)
		attr.Call(l.handle, 20, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	}
	l.build()
	l.showPage(home)
	showWindow.Call(l.handle, 5)
	setFocus.Call(l.actions[navHome])

	var msg winMessage
	getMessage := user32.NewProc("GetMessageW")
	dialogMessage := user32.NewProc("IsDialogMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	for {
		result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			return int32(result) == 0
		}
		if msg.message == wmKeyDown && msg.wParam == 0x1b && l.session != nil {
			l.stop()
			continue
		}
		if msg.message == wmKeyDown && msg.wParam == 0x0d {
			switch msg.window {
			case l.joinCode:
				l.command(acceptInvite)
				continue
			case l.ip:
				l.command(connectIP)
				continue
			}
		}
		if handled, _, _ := dialogMessage.Call(l.handle, uintptr(unsafe.Pointer(&msg))); handled == 0 {
			translate.Call(uintptr(unsafe.Pointer(&msg)))
			dispatch.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

func (l *launcher) add(page int, kind, value string, id int, style uintptr, x, y, w, h int, face uintptr, onPanel bool) uintptr {
	className, label := wide(kind), wide(value)
	hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(label)), wsChild|style,
		uintptr(l.px(x)), uintptr(l.px(y)), uintptr(l.px(w)), uintptr(l.px(h)), l.handle, uintptr(id), l.instance, 0)
	runtime.KeepAlive(className)
	runtime.KeepAlive(label)
	sendMessage.Call(hwnd, wmSetFont, face, 0)
	l.surface[hwnd] = onPanel
	if page < 0 {
		showWindow.Call(hwnd, 5)
	} else {
		l.groups[page] = append(l.groups[page], hwnd)
	}
	return hwnd
}

func (l *launcher) label(page int, text string, x, y, w, h int, face uintptr, onPanel bool) uintptr {
	handle := l.add(page, "STATIC", text, 0, 0, x, y, w, h, face, onPanel)
	if face == l.heading || face == l.title {
		l.textColors[handle] = ink
	}
	return handle
}

func (l *launcher) action(page, id int, text string, x, y, w, h int) uintptr {
	hwnd := l.add(page, "BUTTON", text, id, wsTabStop|0x0b, x, y, w, h, l.font, false) // BS_OWNERDRAW
	l.actions[id], l.labels[id] = hwnd, text
	return hwnd
}

func (l *launcher) edit(page int, text string, x, y, w int, readOnly bool) uintptr {
	style := uintptr(wsTabStop | wsBorder | 0x80) // ES_AUTOHSCROLL
	if readOnly {
		style |= 0x800 // ES_READONLY
	}
	return l.add(page, "EDIT", text, 0, style, x, y, w, 25, l.font, false)
}

func (l *launcher) combo(options []string, selected, y int) uintptr {
	handle := l.add(settings, "COMBOBOX", "", 0, wsTabStop|wsVScroll|3, 370, y, 150, 200, l.font, false)
	for _, option := range options {
		item := wide(option)
		sendMessage.Call(handle, cbAddString, 0, uintptr(unsafe.Pointer(item)))
		runtime.KeepAlive(item)
	}
	sendMessage.Call(handle, cbSetSelection, uintptr(selected), 0)
	return handle
}

func (l *launcher) build() {
	wordmark := l.label(-1, "Eclipse", 16, 24, 156, 36, l.heading, true)
	l.textColors[wordmark] = accent
	l.action(-1, navHome, "Главная", 16, 82, 156, 32)
	l.action(-1, navManual, "Ручное подключение", 16, 119, 156, 32)
	l.action(-1, navSettings, "Настройки", 16, 156, 156, 32)

	l.label(home, "Трансляция", 216, 24, 476, 34, l.heading, false)
	l.label(home, "Показать свой экран", 232, 82, 440, 23, l.title, true)
	l.label(home, "Отправь приглашение гостю, чтобы показать экран этого компьютера.", 232, 108, 440, 20, l.small, true)
	l.action(home, createInvite, "Создать приглашение", 232, 133, 190, 30)
	l.code = l.edit(home, "", 232, 171, 334, true)
	l.action(home, copyInvite, "Копировать", 575, 168, 101, 30)
	l.label(home, "Подключиться к другому компьютеру", 232, 227, 440, 23, l.title, true)
	l.label(home, "Вставь код, полученный от хоста.", 232, 253, 440, 20, l.small, true)
	l.action(home, enterInvite, "Ввести код приглашения", 232, 278, 190, 30)

	l.label(joinForm, "Приглашение Eclipse", 216, 24, 476, 34, l.heading, false)
	l.label(joinForm, "Вставь приглашение целиком.", 216, 76, 476, 22, l.font, false)
	l.joinCode = l.edit(joinForm, "", 216, 106, 476, false)
	l.firstPair = l.add(joinForm, "BUTTON", "Первое сопряжение с этим компьютером", 0,
		wsTabStop|3, 216, 145, 476, 24, l.font, false) // BS_AUTOCHECKBOX
	l.action(joinForm, acceptInvite, "Принять", 216, 181, 111, 32)
	l.action(joinForm, backHome, "Назад", 335, 181, 90, 32)

	l.label(manual, "Ручное подключение", 216, 24, 476, 34, l.heading, false)
	l.label(manual, "Укажи адрес компьютера в локальной сети или существующем туннеле.",
		216, 76, 476, 22, l.small, false)
	l.label(manual, "Хост (IPv4[:порт])", 216, 111, 143, 24, l.font, false)
	l.ip = l.edit(manual, "", 370, 106, 322, false)
	ipHint := wide("192.168.1.1")
	sendMessage.Call(l.ip, 0x1501, 0, uintptr(unsafe.Pointer(ipHint))) // EM_SETCUEBANNER
	runtime.KeepAlive(ipHint)
	l.action(manual, connectIP, "Подключить", 216, 147, 120, 32)
	l.action(manual, pairIP, "Сопряжение", 344, 147, 120, 32)
	l.action(manual, startSunshine, "Запустить Sunshine", 216, 203, 165, 32)
	l.action(manual, startMoonlight, "Запустить Moonlight", 389, 203, 165, 32)
	l.action(manual, showSunshineLogin, "Данные входа Sunshine", 216, 245, 196, 32)

	l.label(settings, "Настройки", 216, 24, 476, 34, l.heading, false)
	l.label(settings, "Параметры применяются при следующем подключении.",
		216, 76, 476, 22, l.small, false)
	l.label(settings, "Разрешение", 216, 112, 145, 24, l.font, false)
	l.res = l.combo(resolutions, 1, 107)
	l.label(settings, "Частота кадров", 216, 151, 145, 24, l.font, false)
	l.fps = l.combo(frameRates, 1, 146)
	l.label(settings, "Битрейт (Мбит/с)", 216, 190, 145, 24, l.font, false)
	l.bitrate = l.combo(bitrates, 0, 185)
	l.label(settings, "Приложение", 216, 229, 145, 24, l.font, false)
	l.app = l.edit(settings, "Desktop", 370, 224, 322, false)

	l.status = l.label(-1, "Готово к подключению", 20, 365, 550, 39, l.small, false)
	l.action(-1, stopSession, "Остановить", 588, 365, 112, 31)
}

func (l *launcher) showPage(page int) {
	l.page = page
	for i, controls := range l.groups {
		for _, child := range controls {
			visible := 0
			if page == i {
				visible = 5
			}
			showWindow.Call(child, uintptr(visible))
		}
	}
	invalidateRect.Call(l.handle, 0, 1)
	for _, id := range []int{navHome, navManual, navSettings} {
		invalidateRect.Call(l.actions[id], 0, 0)
	}
	l.updateActions()
}

func (l *launcher) updateActions() {
	busy := l.session != nil
	for _, id := range []int{createInvite, enterInvite, acceptInvite, connectIP, pairIP, startSunshine, startMoonlight} {
		enable(l.actions[id], !busy)
	}
	enable(l.actions[stopSession], busy && !l.stopping)
	invitationVisible := l.page == home && busy && !l.stopping && controlText(l.code) != ""
	visibility := uintptr(0)
	if invitationVisible {
		visibility = 5
	}
	showWindow.Call(l.code, visibility)
	showWindow.Call(l.actions[copyInvite], visibility)
}

func enable(handle uintptr, enabled bool) {
	value := uintptr(0)
	if enabled {
		value = 1
	}
	enableWindow.Call(handle, value)
}

func (l *launcher) command(id int) {
	switch id {
	case navHome, navManual, navSettings:
		l.showPage(id - navHome)
	case enterInvite:
		l.showPage(joinForm)
		setFocus.Call(l.joinCode)
	case backHome:
		setText(l.joinCode, "")
		l.showPage(home)
		setFocus.Call(l.actions[enterInvite])
	case copyInvite:
		selectAll(l.code)
		sendMessage.Call(l.code, 0x0301, 0, 0) // WM_COPY
		setText(l.status, "Приглашение скопировано.")
	case stopSession:
		l.stop()
	case showSunshineLogin:
		dir := filepath.Join(l.root, "Sunshine")
		login, err := sunshineconfig.ReadLogin(filepath.Join(dir, "config"), filepath.Join(dir, "eclipse.conf"))
		switch {
		case err != nil:
			setText(l.status, "Не удалось прочитать данные входа Sunshine.")
		case login == nil:
			setText(l.status, "Нет пароля Eclipse. При первом запуске Sunshine создаст его, если свой пароль ещё не задан.")
		default:
			messageInfo(l.handle, "Вход в Sunshine", "https://localhost:24061\nЛогин: "+login.Username+"\nПароль: "+login.Password)
		}
	default:
		if l.session == nil {
			l.launchAction(id)
		}
	}
}

func setting(handle uintptr, values []string) string {
	index, _, _ := sendMessage.Call(handle, cbGetSelection, 0, 0)
	if index >= uintptr(len(values)) {
		return values[0]
	}
	return values[index]
}

func (l *launcher) streamSettings(prefix string) []string {
	args := []string{prefix + "resolution", setting(l.res, resolutions), prefix + "fps", setting(l.fps, frameRates)}
	if bitrate, err := strconv.Atoi(setting(l.bitrate, bitrates)); err == nil {
		args = append(args, prefix+"bitrate", strconv.Itoa(bitrate*1000))
	}
	return args
}

func (l *launcher) launchAction(id int) {
	sunshineDir := filepath.Join(l.root, "Sunshine")
	sunshineArgs := []string{"-sunshine", filepath.Join(sunshineDir, "sunshine.exe"), "-sunshine-config", "eclipse.conf",
		"-sunshine-data", filepath.Join(sunshineDir, "config")}
	moonlight := filepath.Join(l.root, "Moonlight", "Moonlight.exe")
	helper := filepath.Join(l.root, "eclipse-direct.exe")
	app := strings.TrimSpace(controlText(l.app))
	if app == "" {
		app = "Desktop"
	}

	switch id {
	case createInvite:
		l.launch(helper, append(sunshineArgs, "-host"),
			true, true, "", "Запускаю Sunshine и создаю приглашение…")
	case acceptInvite:
		code := strings.TrimSpace(controlText(l.joinCode))
		if !isDirectInvitation(code) || strings.ContainsAny(code, "\r\n") {
			setText(l.status, "Вставь полный код приглашения.")
			setFocus.Call(l.joinCode)
			return
		}
		args := append([]string{"-moonlight", moonlight, "-app", app}, l.streamSettings("-")...)
		checked, _, _ := sendMessage.Call(l.firstPair, bmGetCheck, 0, 0)
		if checked == 1 {
			args = append(args, "-pair")
		}
		if l.launch(helper, args, true, false, code, "Устанавливаю прямое соединение…") {
			setText(l.joinCode, "")
			sendMessage.Call(l.firstPair, 0x00f1, 0, 0) // BM_SETCHECK
			l.showPage(home)
		}
	case connectIP, pairIP:
		host := strings.TrimSpace(controlText(l.ip))
		address, _ := netip.ParseAddr(host)
		endpoint, _ := netip.ParseAddrPort(host)
		if !address.Is4() && !(endpoint.Addr().Is4() && endpoint.Port() != 0) {
			setText(l.status, "Введи IPv4-адрес с портом или без него.")
			setFocus.Call(l.ip)
			return
		}
		if id == pairIP {
			l.launch(moonlight, []string{"pair", host}, false, false, "", "Запускаю сопряжение Moonlight…")
			return
		}
		args := append([]string{"stream"}, l.streamSettings("--")...)
		args = append(args, "--", host, app)
		l.launch(moonlight, args, false, false, "", "Подключаю Moonlight…")
	case startSunshine:
		l.launch(helper, append(sunshineArgs, "-sunshine-manual"), true, true, "", "Запускаю Sunshine…")
	case startMoonlight:
		l.launch(moonlight, nil, false, false, "", "Moonlight запущен.")
	}
}

func (l *launcher) launch(path string, args []string, direct, host bool, invitation, status string) bool {
	handle := l.handle
	active, err := startSession(path, args, direct, host, invitation, func(event sessionEvent) {
		l.events <- event
		postMessage.Call(handle, wmSession, 0, 0)
	})
	if err != nil {
		setText(l.status, "Не удалось запустить компонент. Проверь установку Eclipse.")
		return false
	}
	l.session = active
	setText(l.status, status)
	l.updateActions()
	return true
}

func (l *launcher) stop() {
	if l.session == nil || l.stopping {
		return
	}
	l.stopping = true
	l.session.cancel()
	setText(l.code, "")
	setText(l.status, "Завершаю сеанс…")
	l.updateActions()
}

func (l *launcher) handleSession(event sessionEvent) {
	if event.done {
		switch {
		case l.stopping:
			setText(l.status, "Сеанс остановлен.")
		case l.session.failure != "":
			setText(l.status, l.session.failure)
		case event.err != nil && l.session.direct:
			setText(l.status, "Помощник Eclipse завершился без сообщения о причине. Попробуй запустить сеанс заново.")
		case event.err != nil:
			setText(l.status, "Компонент завершился с ошибкой.")
		default:
			setText(l.status, "Сеанс завершён.")
		}
		l.session = nil
		l.stopping = false
		setText(l.code, "")
		l.updateActions()
		if l.closing {
			user32.NewProc("DestroyWindow").Call(l.handle)
		}
		return
	}
	if l.stopping {
		return
	}
	if message, ok := strings.CutPrefix(event.line, "STATUS "); ok {
		setText(l.status, message)
		return
	}
	if message, ok := strings.CutPrefix(event.line, "ERROR "); ok {
		l.session.failure = message
		setText(l.status, message)
		return
	}
	if event.line == "READY" {
		setText(l.code, "")
		l.updateActions()
		setText(l.status, "Прямое соединение установлено.")
	} else {
		setText(l.code, event.line)
		setText(l.status, "Приглашение готово. Отправь код гостю.")
		l.updateActions()
	}
}

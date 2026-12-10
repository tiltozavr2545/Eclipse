package main

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	createWindow   = user32.NewProc("CreateWindowExW")
	defWindowProc  = user32.NewProc("DefWindowProcW")
	sendMessage    = user32.NewProc("SendMessageW")
	postMessage    = user32.NewProc("PostMessageW")
	showWindow     = user32.NewProc("ShowWindow")
	setWindowText  = user32.NewProc("SetWindowTextW")
	enableWindow   = user32.NewProc("EnableWindow")
	invalidateRect = user32.NewProc("InvalidateRect")
	setFocus       = user32.NewProc("SetFocus")
	fillRect       = user32.NewProc("FillRect")
	solidBrush     = gdi32.NewProc("CreateSolidBrush")
	setTextColor   = gdi32.NewProc("SetTextColor")
	setBkColor     = gdi32.NewProc("SetBkColor")
	setBkMode      = gdi32.NewProc("SetBkMode")
	deleteObject   = gdi32.NewProc("DeleteObject")
)

const (
	wsChild   = 0x40000000
	wsTabStop = 0x00010000
	wsBorder  = 0x00800000
	wsVScroll = 0x00200000

	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmEraseBackground = 0x0014
	wmDrawItem        = 0x002b
	wmKeyDown         = 0x0100
	wmCommand         = 0x0111
	wmColorEdit       = 0x0133
	wmColorList       = 0x0134
	wmColorStatic     = 0x0138
	wmSession         = 0x8001

	wmSetFont      = 0x0030
	bmGetCheck     = 0x00f0
	cbAddString    = 0x0143
	cbGetSelection = 0x0147
	cbSetSelection = 0x014e
)

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }

type winMessage struct {
	window         uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	point          point
	private        uint32
}

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu                               uintptr
	name                               *uint16
	smallIcon                          uintptr
}

type drawItem struct {
	controlType, controlID, itemID, action, state uint32
	window, dc                                    uintptr
	bounds                                        rect
	data                                          uintptr
}

func wide(text string) *uint16 {
	ptr, _ := windows.UTF16PtrFromString(text)
	return ptr
}

func color(rgb uint32) uintptr {
	return uintptr((rgb & 0xFF00) | ((rgb & 0xFF0000) >> 16) | ((rgb & 0xFF) << 16))
}

func brush(rgb uint32) uintptr {
	handle, _, _ := solidBrush.Call(color(rgb))
	return handle
}

func setText(handle uintptr, text string) {
	ptr := wide(text)
	setWindowText.Call(handle, uintptr(unsafe.Pointer(ptr)))
	runtime.KeepAlive(ptr)
}

func controlText(handle uintptr) string {
	length, _, _ := user32.NewProc("GetWindowTextLengthW").Call(handle)
	if length == 0 || length > 4096 {
		return ""
	}
	buffer := make([]uint16, length+1)
	user32.NewProc("GetWindowTextW").Call(handle, uintptr(unsafe.Pointer(&buffer[0])), length+1)
	return windows.UTF16ToString(buffer)
}

func selectAll(handle uintptr) {
	sendMessage.Call(handle, 0x00b1, 0, ^uintptr(0)) // EM_SETSEL
}

func font(size, weight, dpi int) uintptr {
	family := wide("Segoe UI")
	height := -size * dpi / 96
	handle, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(height), 0, 0, 0,
		uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(family)))
	runtime.KeepAlive(family)
	return handle
}

func loadIcon(path string) uintptr {
	name := wide(path)
	handle, _, _ := user32.NewProc("LoadImageW").Call(0, uintptr(unsafe.Pointer(name)), 1, 0, 0, 0x50)
	runtime.KeepAlive(name)
	if handle == 0 {
		handle, _, _ = user32.NewProc("LoadIconW").Call(0, 32512)
	}
	return handle
}

func messageBox(title, message string) {
	titlePtr, messagePtr := wide(title), wide(message)
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(messagePtr)), uintptr(unsafe.Pointer(titlePtr)), 0x10)
	runtime.KeepAlive(titlePtr)
	runtime.KeepAlive(messagePtr)
}

func messageInfo(owner uintptr, title, message string) {
	titlePtr, messagePtr := wide(title), wide(message)
	user32.NewProc("MessageBoxW").Call(owner, uintptr(unsafe.Pointer(messagePtr)), uintptr(unsafe.Pointer(titlePtr)), 0x40)
	runtime.KeepAlive(titlePtr)
	runtime.KeepAlive(messagePtr)
}

func windowsDarkMode() *windows.LazyProc {
	proc := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if proc.Find() != nil {
		return nil
	}
	return proc
}

func windowProc(hwnd uintptr, message uint32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	l := &ui
	switch message {
	case wmClose:
		if l.session != nil {
			l.closing = true
			l.stop()
			return 0
		}
	case wmDestroy:
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	case wmEraseBackground:
		l.paint(wParam)
		return 1
	case wmColorEdit, wmColorList:
		setTextColor.Call(wParam, color(ink))
		setBkColor.Call(wParam, color(slate))
		return l.panel
	case wmColorStatic, 0x0135: // WM_CTLCOLORBTN
		if uintptr(lParam) == l.code {
			setTextColor.Call(wParam, color(ink))
			setBkColor.Call(wParam, color(canvas))
			return l.background
		}
		text := l.textColors[uintptr(lParam)]
		if text == 0 {
			text = muted
		}
		setTextColor.Call(wParam, color(text))
		if l.surface[uintptr(lParam)] {
			setBkColor.Call(wParam, color(slate))
			return l.panel
		}
		setBkColor.Call(wParam, color(canvas))
		return l.background
	case wmDrawItem:
		item := (*drawItem)(lParam)
		if item != nil && l.labels[int(item.controlID)] != "" {
			l.drawButton(item)
			return 1
		}
	case wmCommand:
		if wParam>>16 == 0 {
			l.command(int(wParam & 0xffff))
			return 0
		}
	case wmSession:
		select {
		case event := <-l.events:
			l.handleSession(event)
		default:
		}
		return 0
	}
	result, _, _ := defWindowProc.Call(hwnd, uintptr(message), wParam, uintptr(lParam))
	return result
}

func (l *launcher) paint(dc uintptr) {
	l.fill(dc, l.background, 0, 0, windowWidth, windowHeight)
	l.fill(dc, l.panel, 0, 0, 188, 351)
	l.fill(dc, l.border, 0, 351, windowWidth, 352)
	if l.page == home {
		l.fill(dc, l.panel, 216, 66, 692, 210)
		l.fill(dc, l.panel, 216, 216, 692, 322)
	}
}

func (l *launcher) fill(dc, brush uintptr, x1, y1, x2, y2 int) {
	bounds := rect{l.px(x1), l.px(y1), l.px(x2), l.px(y2)}
	fillRect.Call(dc, uintptr(unsafe.Pointer(&bounds)), brush)
}

func (l *launcher) drawButton(item *drawItem) {
	id := int(item.controlID)
	activePage := l.page
	if activePage == joinForm {
		activePage = home
	}
	background, foreground := l.button, ink
	if id >= navHome && id <= navSettings {
		background, foreground = l.panel, muted
		if id-navHome == activePage {
			background, foreground = l.selected, accent
		}
	} else if id == createInvite || id == acceptInvite {
		background, foreground = l.selected, accent
	}
	if item.state&0x0001 != 0 { // ODS_SELECTED
		background = l.selected
	}
	if item.state&0x0004 != 0 { // ODS_DISABLED
		foreground = 0x8693a7
	}
	fillRect.Call(item.dc, uintptr(unsafe.Pointer(&item.bounds)), background)
	selectObject := gdi32.NewProc("SelectObject")
	oldFont, _, _ := selectObject.Call(item.dc, l.font)
	setTextColor.Call(item.dc, color(uint32(foreground)))
	setBkMode.Call(item.dc, 1)
	title := wide(l.labels[id])
	bounds := item.bounds
	flags := uintptr(0x825) // DT_NOPREFIX | DT_SINGLELINE | DT_VCENTER | DT_CENTER
	if id >= navHome && id <= navSettings {
		bounds.left += l.px(12)
		flags &^= 1
	}
	user32.NewProc("DrawTextW").Call(item.dc, uintptr(unsafe.Pointer(title)), ^uintptr(0), uintptr(unsafe.Pointer(&bounds)), flags)
	runtime.KeepAlive(title)
	selectObject.Call(item.dc, oldFont)
	if item.state&0x0010 != 0 { // ODS_FOCUS
		focus := item.bounds
		focus.left += 2
		focus.top += 2
		focus.right -= 2
		focus.bottom -= 2
		user32.NewProc("DrawFocusRect").Call(item.dc, uintptr(unsafe.Pointer(&focus)))
	}
}

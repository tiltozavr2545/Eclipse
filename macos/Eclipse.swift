import Cocoa
import Darwin

// MARK: - Theme

private enum Palette {
    // Dark blue graphite canvas, slate surfaces, cool periwinkle accent.
    static let canvas = NSColor(srgbRed: 0x12 / 255.0, green: 0x19 / 255.0, blue: 0x23 / 255.0, alpha: 1)
    static let surface = NSColor(srgbRed: 0x1B / 255.0, green: 0x26 / 255.0, blue: 0x35 / 255.0, alpha: 1)
    static let accent = NSColor(srgbRed: 0xB4 / 255.0, green: 0xBF / 255.0, blue: 0xFF / 255.0, alpha: 1)
}

private enum Page: Int, CaseIterable {
    case home, manual, settings

    var title: String {
        switch self {
        case .home: return "Главная"
        case .manual: return "Ручное подключение"
        case .settings: return "Настройки"
        }
    }
}

// MARK: - Helpers

func validateIPv4(_ s: String) -> Bool {
    var addr = in_addr()
    return inet_pton(AF_INET, s, &addr) == 1
}

func validateManualHost(_ host: String) -> Bool {
    let parts = host.split(separator: ":", maxSplits: 1, omittingEmptySubsequences: false)
    guard let address = parts.first, validateIPv4(String(address)) else { return false }
    if parts.count == 1 { return true }
    let port = parts[1]
    return port.utf8.allSatisfy { (48...57).contains($0) } && (UInt16(port) ?? 0) > 0
}

func isDirectInvitation(_ line: String) -> Bool {
    line.hasPrefix("eclipse2:")
}

// Bound each line from the session helper and each submitted invitation.
let hostLineLimit = 512
private let sunshineBasePort = 24060

private func readSessionLines(from reader: FileHandle, onLine: (String) -> Void) {
    var chunk = [UInt8](repeating: 0, count: hostLineLimit)
    var line = Data()
    var oversized = false
    while true {
        // A single pipe read delivers short messages without waiting for a full buffer or EOF.
        let count = Darwin.read(reader.fileDescriptor, &chunk, hostLineLimit)
        if count < 0 && errno == EINTR { continue }
        guard count > 0 else { return }
        for byte in chunk.prefix(count) {
            if byte == 10 {
                if !oversized { onLine(String(decoding: line, as: UTF8.self)) }
                line.removeAll(keepingCapacity: true)
                oversized = false
            } else if line.count < hostLineLimit {
                line.append(byte)
            } else {
                oversized = true
            }
        }
    }
}

private struct SunshineLogin: Decodable {
    let username: String
    let password: String
}

func isBase64URLCode(_ s: String) -> Bool {
    let bytes = Array(s.utf8)
    guard bytes.count == 43 else { return false }
    return bytes.allSatisfy { b in
        (65...90).contains(b) || (97...122).contains(b) || (48...57).contains(b) || b == 45 || b == 95
    }
}

// Splits a shareable invitation line: origin, one ASCII space, one-time code.
func splitInviteLine(_ line: String) -> (origin: String, code: String)? {
    let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
    guard trimmed.utf8.filter({ $0 == 0x20 }).count == 1 else { return nil }
    let parts = trimmed.split(separator: " ", omittingEmptySubsequences: false)
    guard parts.count == 2, !parts[0].isEmpty, isBase64URLCode(String(parts[1])) else { return nil }
    return (String(parts[0]), String(parts[1]))
}

func findMoonlight() -> String? {
    let url = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/Moonlight.app")
    guard let bundle = Bundle(url: url), bundle.bundleIdentifier == "com.moonlight-stream.Moonlight",
          let executable = bundle.executableURL,
          FileManager.default.isExecutableFile(atPath: executable.path) else { return nil }
    return executable.path
}

func streamArgs(_ host: String, _ res: String, _ fps: String, _ bw: String, _ app: String) -> [String] {
    var a = ["stream", "--resolution", res, "--fps", fps]
    if !bw.isEmpty {
        if let mbps = Int(bw), [5, 10, 20, 40, 60, 80].contains(mbps) {
            a += ["--bitrate", String(mbps * 1000)]
        }
    }
    a += ["--", host, app]
    return a
}

func pairArgs(_ host: String) -> [String] {
    return ["pair", host]
}

private func streamingDataDirectory() throws -> URL {
    let fm = FileManager.default
    let support = try fm.url(for: .applicationSupportDirectory, in: .userDomainMask,
                             appropriateFor: nil, create: true)
    let directory = support.appendingPathComponent("Eclipse/Streaming", isDirectory: true)
    try fm.createDirectory(at: directory, withIntermediateDirectories: true,
                           attributes: [.posixPermissions: 0o700])
    // Moonlight 6.1 uses this marker to keep settings and logs in its working directory.
    let marker = directory.appendingPathComponent("portable.dat")
    if !fm.fileExists(atPath: marker.path) {
        try Data().write(to: marker, options: .withoutOverwriting)
    }
    return directory
}

// MARK: - AppDelegate

class AppDelegate: NSObject, NSApplicationDelegate {
    var window: NSWindow!

    var resPopup: NSPopUpButton!
    var fpsPopup: NSPopUpButton!
    var bwPopup: NSPopUpButton!
    var appField: NSTextField!
    var hostField: NSTextField!
    var statusLabel: NSTextField!
    var process: Process?
    private static let sunshineRuntime = Bundle.main.bundleURL
        .appendingPathComponent("Contents/Helpers/Sunshine.app/Contents/MacOS", isDirectory: true)
    private var sunshineAvailable: Bool {
        FileManager.default.isExecutableFile(
            atPath: Self.sunshineRuntime.appendingPathComponent("Sunshine").path)
    }
    private var invitationTask: Process?

    private var hostedInvitation: Process?
    private var hostedInvitationInput: FileHandle?
    private var hostedInvitationFailure: String?
    private var stoppingProcess = false

    private var createInvitationButton: NSButton!
    private var hostedInvitationCode: NSTextField!
    private var hostedInvitationRow: NSStackView!
    private var sessionStopButton: NSButton!

    private var activePage: Page = .home
    private var sideButtons: [NSButton] = []
    private var pageViews: [Page: NSView] = [:]

    private func configureMenu() {
        let main = NSMenu()
        let app = NSMenuItem()
        app.submenu = NSMenu()
        app.submenu?.addItem(withTitle: "Завершить Eclipse", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        main.addItem(app)
        let edit = NSMenuItem()
        edit.submenu = NSMenu(title: "Правка")
        edit.submenu?.addItem(withTitle: "Копировать", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.submenu?.addItem(withTitle: "Вставить", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        main.addItem(edit)
        NSApp.mainMenu = main
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.regular)
        configureMenu()
        window = buildWindow()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationWillTerminate(_ notification: Notification) {
        closeHostedInvitation()
        if let task = invitationTask, task.isRunning { task.terminate() }
        terminateProcess()
    }

    // MARK: Window

    func buildWindow() -> NSWindow {
        let style: NSWindow.StyleMask = [.titled, .closable]
        let w = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 720, height: 410),
                         styleMask: style, backing: .buffered, defer: false)
        w.title = "Eclipse"
        w.appearance = NSAppearance(named: .darkAqua)
        w.isReleasedWhenClosed = false
        w.backgroundColor = Palette.canvas

        guard let content = w.contentView else { w.center(); return w }
        content.wantsLayer = true
        content.layer?.backgroundColor = Palette.canvas.cgColor

        let sidebar = NSView()
        sidebar.wantsLayer = true
        sidebar.layer?.backgroundColor = Palette.surface.cgColor

        buildSettingsControls()
        pageViews = [.home: buildHomePage(), .manual: buildManualPage(),
                     .settings: buildSettingsPage()]

        let wordmark = makeHeading("Eclipse")
        wordmark.textColor = Palette.accent
        sideButtons = Page.allCases.map(makeSideButton)
        let navigation = NSStackView(views: [wordmark] + sideButtons)
        navigation.orientation = .vertical
        navigation.alignment = .leading
        navigation.spacing = 6
        navigation.setCustomSpacing(30, after: wordmark)
        navigation.translatesAutoresizingMaskIntoConstraints = false
        sidebar.addSubview(navigation)

        statusLabel = makeHint("Готово к подключению")
        statusLabel.maximumNumberOfLines = 3
        statusLabel.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        sessionStopButton = makeButton("Остановить", action: #selector(stopButton(_:)), keyEquivalent: "\u{1b}")
        sessionStopButton.controlSize = .small
        sessionStopButton.font = .systemFont(ofSize: NSFont.smallSystemFontSize)
        sessionStopButton.setContentHuggingPriority(.required, for: .horizontal)
        sessionStopButton.setContentCompressionResistancePriority(.required, for: .horizontal)
        statusLabel.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let footer = NSStackView(views: [statusLabel, sessionStopButton])
        footer.orientation = .horizontal
        footer.alignment = .centerY
        footer.distribution = .fill
        footer.spacing = 12
        let divider = makeSeparator()
        for view in [sidebar, divider, footer] {
            view.translatesAutoresizingMaskIntoConstraints = false
            content.addSubview(view)
        }
        NSLayoutConstraint.activate([
            sidebar.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            sidebar.topAnchor.constraint(equalTo: content.topAnchor),
            sidebar.bottomAnchor.constraint(equalTo: divider.topAnchor),
            sidebar.widthAnchor.constraint(equalToConstant: 188),
            navigation.leadingAnchor.constraint(equalTo: sidebar.leadingAnchor, constant: 16),
            navigation.trailingAnchor.constraint(lessThanOrEqualTo: sidebar.trailingAnchor, constant: -12),
            navigation.topAnchor.constraint(equalTo: sidebar.topAnchor, constant: 27),
            divider.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            divider.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            divider.bottomAnchor.constraint(equalTo: footer.topAnchor),
            footer.leadingAnchor.constraint(equalTo: content.leadingAnchor, constant: 20),
            footer.trailingAnchor.constraint(equalTo: content.trailingAnchor, constant: -20),
            footer.bottomAnchor.constraint(equalTo: content.bottomAnchor),
            footer.heightAnchor.constraint(equalToConstant: 44)
        ])
        for page in Page.allCases {
            guard let view = pageViews[page] else { continue }
            view.translatesAutoresizingMaskIntoConstraints = false
            content.addSubview(view)
            NSLayoutConstraint.activate([
                view.leadingAnchor.constraint(equalTo: sidebar.trailingAnchor),
                view.trailingAnchor.constraint(equalTo: content.trailingAnchor),
                view.topAnchor.constraint(equalTo: content.topAnchor),
                view.bottomAnchor.constraint(equalTo: divider.topAnchor)
            ])
        }

        updateSessionControls()
        showPage(.home)
        w.center()
        return w
    }

    // MARK: Sidebar

    private func makeSideButton(_ page: Page) -> NSButton {
        let button = NSButton(title: page.title, target: self, action: #selector(sideChanged(_:)))
        button.isBordered = false
        button.wantsLayer = true
        button.layer?.cornerRadius = 6
        button.widthAnchor.constraint(equalToConstant: 156).isActive = true
        button.heightAnchor.constraint(equalToConstant: 32).isActive = true
        button.tag = page.rawValue
        button.font = NSFont.systemFont(ofSize: 13)
        return button
    }

    @objc private func sideChanged(_ sender: NSButton) {
        guard let page = Page(rawValue: sender.tag) else { return }
        showPage(page)
    }

    private func showPage(_ page: Page) {
        activePage = page
        let paragraph = NSMutableParagraphStyle()
        paragraph.alignment = .left
        paragraph.firstLineHeadIndent = 12
        for button in sideButtons {
            let selected = button.tag == page.rawValue
            button.layer?.backgroundColor = selected ? Palette.accent.withAlphaComponent(0.16).cgColor : nil
            button.attributedTitle = NSAttributedString(string: button.title, attributes: [
                .foregroundColor: selected ? Palette.accent : NSColor.secondaryLabelColor,
                .font: NSFont.systemFont(ofSize: 13, weight: selected ? .semibold : .regular),
                .paragraphStyle: paragraph
            ])
            button.setAccessibilityValue(selected ? 1 : 0)
        }
        for (key, view) in pageViews { view.isHidden = key != page }
        window?.recalculateKeyViewLoop()
    }

    // MARK: Building blocks

    private func makeHeading(_ text: String) -> NSTextField {
        let label = NSTextField(labelWithString: text)
        label.font = NSFont.systemFont(ofSize: 24, weight: .semibold)
        label.textColor = .labelColor
        label.alignment = .left
        return label
    }

    private func makeHint(_ text: String) -> NSTextField {
        let label = NSTextField(wrappingLabelWithString: text)
        label.textColor = .secondaryLabelColor
        label.font = NSFont.systemFont(ofSize: 12)
        label.alignment = .left
        return label
    }

    private func makeButton(_ title: String, action: Selector, keyEquivalent: String = "") -> NSButton {
        let button = NSButton(title: title, target: self, action: action)
        button.bezelStyle = .rounded
        button.keyEquivalent = keyEquivalent
        return button
    }

    private func makeSeparator() -> NSBox {
        let box = NSBox(frame: .zero)
        box.boxType = .separator
        return box
    }

    private func makeField(placeholder: String, text: String = "") -> NSTextField {
        let f = NSTextField(string: text)
        f.placeholderString = placeholder
        f.textColor = .labelColor
        f.font = NSFont.systemFont(ofSize: 13)
        f.alignment = .left
        f.setContentHuggingPriority(.defaultLow, for: .horizontal)
        return f
    }

    private func makeRow(_ label: String, _ control: NSView) -> NSView {
        let nameLabel = NSTextField(labelWithString: label)
        nameLabel.font = NSFont.systemFont(ofSize: 12)
        nameLabel.textColor = .secondaryLabelColor
        nameLabel.alignment = .left
        nameLabel.setContentHuggingPriority(.required, for: .horizontal)
        nameLabel.setContentCompressionResistancePriority(.required, for: .horizontal)
        control.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let row = NSStackView(views: [nameLabel, control])
        row.orientation = .horizontal
        nameLabel.widthAnchor.constraint(equalToConstant: 142).isActive = true
        control.setAccessibilityLabel(label)
        row.spacing = 10
        return row
    }

    // MARK: Home page

    private func buildHomePage() -> NSView {
        let hostActions = makeHostActions()
        let hostHint = sunshineAvailable
            ? "Отправь приглашение гостю, чтобы показать экран этого компьютера."
            : "Для трансляции нужен Sunshine из установочного пакета Eclipse."
        let hostPanel = makeInvitationPanel("Показать свой экран", hint: hostHint, action: hostActions)
        hostActions.widthAnchor.constraint(equalTo: hostPanel.widthAnchor, constant: -32).isActive = true
        let join = makeButton("Ввести код приглашения", action: #selector(resolveInvite(_:)))

        return makePage([
            makeHeading("Трансляция"),
            hostPanel,
            makeInvitationPanel("Подключиться к другому компьютеру",
                                hint: "Вставь код, полученный от хоста.", action: join)
        ])
    }

    private func makeHostActions() -> NSView {
        createInvitationButton = makeButton("Создать приглашение", action: #selector(createInvite(_:)))
        createInvitationButton.contentTintColor = Palette.accent
        hostedInvitationCode = makeField(placeholder: "")
        hostedInvitationCode.isEditable = false
        hostedInvitationCode.isSelectable = true
        hostedInvitationCode.cell?.usesSingleLineMode = true
        hostedInvitationCode.lineBreakMode = .byTruncatingTail
        hostedInvitationCode.font = .monospacedSystemFont(ofSize: 12, weight: .regular)
        hostedInvitationCode.setAccessibilityLabel("Код приглашения")
        hostedInvitationCode.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)

        let copy = makeButton("Копировать", action: #selector(copyInvite(_:)))
        copy.setContentHuggingPriority(.required, for: .horizontal)
        copy.setContentCompressionResistancePriority(.required, for: .horizontal)
        hostedInvitationRow = NSStackView(views: [hostedInvitationCode, copy])
        hostedInvitationRow.orientation = .horizontal
        hostedInvitationRow.alignment = .centerY
        hostedInvitationRow.distribution = .fill
        hostedInvitationRow.spacing = 8

        let actions = NSView()
        let controls: [NSView] = [createInvitationButton, hostedInvitationRow]
        for view in controls {
            view.translatesAutoresizingMaskIntoConstraints = false
            actions.addSubview(view)
            view.leadingAnchor.constraint(equalTo: actions.leadingAnchor).isActive = true
            view.centerYAnchor.constraint(equalTo: actions.centerYAnchor).isActive = true
        }
        actions.heightAnchor.constraint(equalToConstant: 28).isActive = true
        hostedInvitationRow.trailingAnchor.constraint(equalTo: actions.trailingAnchor).isActive = true
        return actions
    }

    private func makeInvitationPanel(_ title: String, hint: String, action: NSView) -> NSView {
        let heading = NSTextField(labelWithString: title)
        heading.font = NSFont.systemFont(ofSize: 15, weight: .semibold)
        let panel = NSStackView(views: [heading, makeHint(hint), action])
        panel.orientation = .vertical
        panel.alignment = .leading
        panel.spacing = 8
        panel.edgeInsets = NSEdgeInsets(top: 16, left: 16, bottom: 16, right: 16)
        panel.wantsLayer = true
        panel.layer?.backgroundColor = Palette.surface.cgColor
        panel.layer?.cornerRadius = 10
        return panel
    }

    private func makePage(_ views: [NSView]) -> NSView {
        let page = NSView()
        let stack = NSStackView(views: views)
        stack.orientation = .vertical
        stack.alignment = .leading
        stack.spacing = 16
        stack.translatesAutoresizingMaskIntoConstraints = false
        page.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: page.leadingAnchor, constant: 28),
            stack.trailingAnchor.constraint(equalTo: page.trailingAnchor, constant: -28),
            stack.topAnchor.constraint(equalTo: page.topAnchor, constant: 26)
        ])
        for view in views {
            view.widthAnchor.constraint(equalTo: page.widthAnchor, constant: -56).isActive = true
        }
        return page
    }

    // MARK: Manual page

    private func buildManualPage() -> NSView {
        hostField = makeField(placeholder: "192.168.1.1")
        hostField.target = self
        hostField.action = #selector(connectFromManual(_:))
        let connect = makeButton("Подключить", action: #selector(connectFromManual(_:)), keyEquivalent: "\r")
        let pair = makeButton("Сопряжение", action: #selector(pairButton(_:)))
        let sunshine = makeButton("Запустить Sunshine", action: #selector(startHost(_:)))
        sunshine.isHidden = !sunshineAvailable
        let actions = NSStackView(views: [connect, pair, sunshine, NSView()])
        actions.spacing = 8
        let login = makeButton("Данные входа Sunshine", action: #selector(showSunshineLogin(_:)))
        login.isHidden = !sunshineAvailable

        return makePage([
            makeHeading("Ручное подключение"),
            makeHint("Укажи адрес компьютера в локальной сети или существующем туннеле."),
            makeRow("Хост (IPv4[:порт])", hostField),
            actions,
            login
        ])
    }

    // Return in the IPv4 field connects, but only while the manual page is visible.
    @objc private func connectFromManual(_ sender: Any?) {
        guard activePage == .manual else { return }
        startButton(sender)
    }

    // MARK: Settings page

    private func buildSettingsControls() {
        resPopup = NSPopUpButton(frame: .zero, pullsDown: false)
        resPopup.addItems(withTitles: ["1280x720", "1920x1080", "2560x1440", "3840x2160"])
        resPopup.selectItem(withTitle: "1920x1080")

        fpsPopup = NSPopUpButton(frame: .zero, pullsDown: false)
        fpsPopup.addItems(withTitles: ["30", "60", "120"])
        fpsPopup.selectItem(withTitle: "60")

        bwPopup = NSPopUpButton(frame: .zero, pullsDown: false)
        bwPopup.addItems(withTitles: ["Авто", "5", "10", "20", "40", "60", "80"])

        appField = makeField(placeholder: "", text: "Desktop")
    }

    private func buildSettingsPage() -> NSView {
        makePage([
            makeHeading("Настройки"),
            makeHint("Параметры применяются при следующем подключении."),
            makeRow("Разрешение", resPopup),
            makeRow("Частота кадров", fpsPopup),
            makeRow("Битрейт (Мбит/с)", bwPopup),
            makeRow("Приложение", appField)
        ])
    }

    // MARK: State

    func currentHost() -> String { hostField.stringValue.trimmingCharacters(in: .whitespacesAndNewlines) }
    func currentRes() -> String { resPopup.titleOfSelectedItem ?? "1920x1080" }
    func currentFps() -> String { fpsPopup.titleOfSelectedItem ?? "60" }
    func currentBw() -> String {
        let t = bwPopup.titleOfSelectedItem ?? "Авто"
        return t == "Авто" ? "" : t
    }
    func currentApp() -> String { appField.stringValue.trimmingCharacters(in: .whitespacesAndNewlines) }

    func setStatus(_ msg: String) {
        statusLabel.stringValue = msg
        updateSessionControls()
    }

    private func updateSessionControls() {
        let hasCode = !hostedInvitationCode.stringValue.isEmpty
        let idle = hostedInvitation == nil && invitationTask == nil && process == nil
        let canStop = hostedInvitationInput != nil || invitationTask != nil || (process != nil && !stoppingProcess)
        createInvitationButton.isHidden = hasCode
        createInvitationButton.isEnabled = idle && sunshineAvailable
        hostedInvitationRow.isHidden = !hasCode
        sessionStopButton.isHidden = !canStop
    }

    // MARK: Actions

    @objc private func resolveInvite(_ sender: Any?) {
        guard invitationTask == nil, hostedInvitation == nil, process == nil else { return }

        let alert = NSAlert()
        alert.messageText = "Приглашение Eclipse"
        alert.informativeText = "Вставь приглашение целиком."
        let form = NSView(frame: NSRect(x: 0, y: 0, width: 340, height: 88))
        let invitation = NSTextField(frame: NSRect(x: 0, y: 64, width: 340, height: 24))
        invitation.placeholderString = "Строка приглашения от хоста"
        let first = NSButton(checkboxWithTitle: "Первое сопряжение с этим компьютером", target: nil, action: nil)
        first.frame = NSRect(x: 0, y: 35, width: 340, height: 22)
        let lan = NSButton(checkboxWithTitle: "Разрешить HTTP в тестовой локальной сети", target: nil, action: nil)
        lan.frame = NSRect(x: 0, y: 8, width: 340, height: 22)
        [invitation, first, lan].forEach(form.addSubview)
        invitation.nextKeyView = first
        first.nextKeyView = lan
        lan.nextKeyView = invitation
        alert.accessoryView = form
        alert.window.initialFirstResponder = invitation
        alert.addButton(withTitle: "Принять")
        alert.addButton(withTitle: "Отмена")
        guard alert.runModal() == .alertFirstButtonReturn else { return }

        let invitationLine = invitation.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard invitationLine.utf8.count < hostLineLimit else {
            setStatus("Вставь полную строку приглашения.")
            return
        }
        if isDirectInvitation(invitationLine) {
            joinInternet(invitationLine, pair: first.state == .on)
            return
        }
        guard splitInviteLine(invitationLine) != nil else {
            setStatus("Вставь полную строку приглашения.")
            return
        }

        let child = Process()
        child.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/eclipse-invite")
        child.arguments = ["join"] + (lan.state == .on ? ["-lan"] : [])
        let input = Pipe()
        let output = Pipe()
        child.standardInput = input
        child.standardOutput = output
        child.standardError = FileHandle.nullDevice
        child.terminationHandler = { [weak self] task in
            let data = output.fileHandleForReading.readDataToEndOfFile()
            let host = String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            DispatchQueue.main.async {
                guard let self, self.invitationTask === task else { return }
                self.invitationTask = nil
                if task.terminationStatus == 0 && validateIPv4(host) {
                    self.hostField.stringValue = host
                    // The legacy invitation resolves to an IPv4 address: show the manual page.
                    self.showPage(.manual)
                    self.setStatus("Приглашение принято. Выполни сопряжение при первом входе, затем подключись.")
                } else {
                    self.setStatus("Не удалось принять приглашение. Проверь сервер и запроси новый код.")
                }
            }
        }
        invitationTask = child
        do {
            try child.run()
            setStatus("Проверяю приглашение…")
            defer { input.fileHandleForWriting.closeFile() }
            try input.fileHandleForWriting.write(contentsOf: Data((invitationLine + "\n").utf8))
        } catch {
            if child.isRunning { child.terminate() }
            invitationTask = nil
            setStatus("Не удалось запустить проверку приглашения.")
        }
    }

    private func joinInternet(_ invitation: String, pair: Bool) {
        guard let moonlight = findMoonlight() else {
            setStatus("Moonlight отсутствует в пакете Eclipse или не запускается.")
            return
        }
        guard let directory = try? streamingDataDirectory() else {
            setStatus("Не удалось открыть папку данных Eclipse для Moonlight.")
            return
        }
        let task = Process()
        task.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/eclipse-direct")
        let app = currentApp().isEmpty ? "Desktop" : currentApp()
        var args = ["-moonlight", moonlight, "-moonlight-dir", directory.path,
                    "-resolution", currentRes(), "-fps", currentFps(), "-app", app]
        if let mbps = Int(currentBw()) { args += ["-bitrate", String(mbps * 1000)] }
        if pair { args.append("-pair") }
        task.arguments = args
        let input = Pipe()
        let output = Pipe()
        task.standardInput = input
        task.standardOutput = output
        task.standardError = FileHandle.nullDevice
        do {
            try task.run()
        } catch {
            setStatus("Не удалось запустить интернет-подключение.")
            return
        }
        hostedInvitation = task
        hostedInvitationInput = input.fileHandleForWriting
        readSessionOutput(output, from: task) { owner, line in
            guard line == "READY" else { return }
            owner.setStatus("Прямое соединение установлено. Запускаю Moonlight…")
        }
        do {
            try input.fileHandleForWriting.write(contentsOf: Data((invitation + "\n").utf8))
            setStatus("Устанавливаю прямое соединение…")
        } catch {
            closeHostedInvitation()
            setStatus("Не удалось запустить интернет-подключение.")
        }
    }

    @objc func startButton(_ sender: Any?) {
        let host = currentHost()
        guard validateManualHost(host) else { setStatus("Введи IPv4-адрес с портом или без него."); return }
        guard let moonlight = findMoonlight() else { setStatus("В пакете Eclipse отсутствует компонент стрима."); return }

        let app = currentApp()
        guard !app.isEmpty else { setStatus("Введи название приложения в Sunshine."); return }
        let args = streamArgs(host, currentRes(), currentFps(), currentBw(), app)
        launch(moonlight, args: args, statusRunning: "Подключение к \(host)…")
    }

    @objc func pairButton(_ sender: Any?) {
        let host = currentHost()
        guard validateManualHost(host) else { setStatus("Введи IPv4-адрес с портом или без него."); return }
        guard let moonlight = findMoonlight() else { setStatus("В пакете Eclipse отсутствует компонент стрима."); return }

        let args = pairArgs(host)
        launch(moonlight, args: args, statusRunning: "Сопряжение с \(host)…")
    }

    private func prepareSunshine() throws -> (executable: URL, config: URL, directory: URL, environment: [String: String]) {
        let runtime = Self.sunshineRuntime
        let sunshine = runtime.appendingPathComponent("Sunshine")
        let fm = FileManager.default
        guard fm.isExecutableFile(atPath: sunshine.path) else {
            throw CocoaError(.fileNoSuchFile)
        }
        let support = try fm.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                 appropriateFor: nil, create: true)
        let home = support.appendingPathComponent("Eclipse/Host", isDirectory: true)
        let configDir = home.appendingPathComponent(".config/sunshine", isDirectory: true)
        try fm.createDirectory(at: configDir, withIntermediateDirectories: true,
                               attributes: [.posixPermissions: 0o700])
        let config = configDir.appendingPathComponent("sunshine.conf")
        if !fm.fileExists(atPath: config.path) {
            let defaults = """
            upnp = disabled
            origin_web_ui_allowed = pc
            lan_encryption_mode = 2
            wan_encryption_mode = 2
            """
            try Data((defaults + "\n").utf8).write(to: config, options: .withoutOverwriting)
        }
        var environment = ProcessInfo.processInfo.environment
        environment["HOME"] = home.path
        let directory = runtime.deletingLastPathComponent().appendingPathComponent("Resources")
        return (sunshine, config, directory, environment)
    }

    @objc private func startHost(_ sender: Any?) {
        guard process == nil, hostedInvitation == nil, invitationTask == nil else { return }
        launchSunshine(manual: true)
    }

    @objc private func showSunshineLogin(_ sender: Any?) {
        do {
            let host = try prepareSunshine()
            let task = Process()
            task.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/eclipse-direct")
            task.arguments = ["-sunshine-login", "-sunshine-config", host.config.path,
                              "-sunshine-data", host.config.deletingLastPathComponent().path]
            task.standardInput = FileHandle.nullDevice
            task.standardError = FileHandle.nullDevice
            let output = Pipe()
            task.standardOutput = output
            try task.run()
            try? output.fileHandleForWriting.close()
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                let data = output.fileHandleForReading.readDataToEndOfFile()
                task.waitUntilExit()
                DispatchQueue.main.async {
                    guard let self else { return }
                    do {
                        guard task.terminationStatus == 0 else {
                            throw CocoaError(.fileReadUnknown)
                        }
                        guard let login = try JSONDecoder().decode(SunshineLogin?.self, from: data) else {
                            self.setStatus("Нет пароля Eclipse. При первом запуске Sunshine создаст его, если свой пароль ещё не задан.")
                            return
                        }
                        let alert = NSAlert()
                        alert.messageText = "Вход в Sunshine"
                        alert.informativeText = "https://localhost:\(sunshineBasePort + 1)"
                        let field = NSTextField(labelWithString: "Логин: \(login.username)\nПароль: \(login.password)")
                        field.isSelectable = true
                        field.frame = NSRect(x: 0, y: 0, width: 360, height: 45)
                        alert.accessoryView = field
                        alert.addButton(withTitle: "Закрыть")
                        alert.runModal()
                    } catch {
                        self.setStatus("Не удалось прочитать данные входа Sunshine.")
                    }
                }
            }
        } catch {
            setStatus("Не удалось прочитать данные входа Sunshine.")
        }
    }

    @objc private func createInvite(_ sender: Any?) {
        guard hostedInvitation == nil, invitationTask == nil, process == nil else {
            setStatus("Заверши текущий стрим перед созданием приглашения.")
            return
        }
        launchSunshine(manual: false)
    }

    private func launchSunshine(manual: Bool) {
        let host: (executable: URL, config: URL, directory: URL, environment: [String: String])
        do {
            host = try prepareSunshine()
        } catch CocoaError.fileNoSuchFile {
            setStatus("Sunshine отсутствует в пакете Eclipse или не запускается.")
            return
        } catch {
            setStatus("Не удалось подготовить папку или настройки Sunshine.")
            return
        }
        let task = Process()
        task.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/eclipse-direct")
        task.arguments = [manual ? "-sunshine-manual" : "-host", "-sunshine", host.executable.path,
                          "-sunshine-config", host.config.path, "-sunshine-dir", host.directory.path,
                          "-sunshine-data", host.config.deletingLastPathComponent().path]
        task.environment = host.environment
        let input = Pipe()
        let output = Pipe()
        task.standardInput = input
        task.standardOutput = output
        task.standardError = FileHandle.nullDevice
        do {
            try task.run()
        } catch {
            setStatus("Не удалось создать приглашение.")
            return
        }
        hostedInvitation = task
        hostedInvitationInput = input.fileHandleForWriting
        setStatus("Проверяю доступность порта и запускаю Sunshine…")
        readSessionOutput(output, from: task) { owner, line in
            if line == "READY" {
                owner.hostedInvitationCode.stringValue = ""
                owner.setStatus("Гость подключился. Трансляция готова.")
            } else if !manual && isDirectInvitation(line) {
                owner.hostedInvitationCode.stringValue = line
                owner.setStatus("Одноразовый код готов и действует пять минут.")
            }
        }
    }

    private func readSessionOutput(_ output: Pipe, from task: Process,
                                   onLine: @escaping (AppDelegate, String) -> Void) {
        try? output.fileHandleForWriting.close()
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            readSessionLines(from: output.fileHandleForReading) { message in
                DispatchQueue.main.async {
                    guard let self, self.hostedInvitation === task,
                          self.hostedInvitationInput != nil else { return }
                    if message.hasPrefix("STATUS ") {
                        self.setStatus(String(message.dropFirst(7)))
                    } else if message.hasPrefix("ERROR ") {
                        let failure = String(message.dropFirst(6))
                        self.hostedInvitationFailure = failure
                        self.hostedInvitationCode.stringValue = ""
                        self.setStatus(failure)
                    } else {
                        onLine(self, message)
                    }
                }
            }
            task.waitUntilExit()
            DispatchQueue.main.async {
                guard let self, self.hostedInvitation === task else { return }
                let stopped = self.hostedInvitationInput == nil
                let failure = self.hostedInvitationFailure
                self.hostedInvitation = nil
                self.closeHostedInvitation()
                guard !stopped else {
                    self.updateSessionControls()
                    return
                }
                self.setStatus(failure ?? (task.terminationStatus == 0 ? "Сеанс завершён." :
                    "Помощник Eclipse завершился без сообщения о причине."))
            }
        }
    }

    @objc private func copyInvite(_ sender: Any?) {
        let code = hostedInvitationCode.stringValue
        guard !code.isEmpty else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(code, forType: .string)
        setStatus("Строка приглашения скопирована.")
    }

    private func closeHostedInvitation() {
        hostedInvitationInput?.closeFile()
        hostedInvitationInput = nil
        hostedInvitationFailure = nil
        hostedInvitationCode?.stringValue = ""
    }

    @objc func stopButton(_ sender: Any?) {
        guard !sessionStopButton.isHidden else { return }
        closeHostedInvitation()
        let task = invitationTask
        invitationTask = nil
        if task?.isRunning == true { task?.terminate() }
        if process != nil {
            stoppingProcess = true
            terminateProcess()
        }
        setStatus("Остановлено")
    }

    // MARK: Process Management

    private func launch(_ executable: String, args: [String], statusRunning: String) {
        guard process == nil, invitationTask == nil, hostedInvitation == nil else {
            setStatus("Дождись завершения текущего подключения.")
            return
        }

        let directory: URL
        do {
            directory = try streamingDataDirectory()
        } catch {
            setStatus("Не удалось открыть папку настроек Eclipse.")
            return
        }

        let task = Process()
        task.executableURL = URL(fileURLWithPath: executable)
        task.arguments = args
        task.currentDirectoryURL = directory
        task.standardOutput = FileHandle.nullDevice
        task.standardError = FileHandle.nullDevice

        task.terminationHandler = { [weak self] p in
            DispatchQueue.main.async {
                guard let self = self else { return }
                if self.process === p {
                    self.process = nil
                    if self.stoppingProcess {
                        self.stoppingProcess = false
                        self.updateSessionControls()
                        return
                    }
                    if p.terminationReason == .uncaughtSignal {
                        self.setStatus("Подключение завершилось.")
                    } else if p.terminationStatus == 0 {
                        self.setStatus("Moonlight завершил работу.")
                    } else {
                        self.setStatus("Moonlight завершился с кодом \(p.terminationStatus).")
                    }
                }
            }
        }

        process = task
        do {
            try task.run()
            setStatus(statusRunning)
        } catch {
            process = nil
            setStatus("Ошибка запуска: \(error.localizedDescription)")
        }
    }

    private func terminateProcess() {
        guard let process, process.isRunning else { return }
        process.terminate()
    }
}

// MARK: - Self-test

private func testSessionOutput() {
    let pipe = Pipe()
    let limitLine = String(repeating: "x", count: hostLineLimit)
    let invitationRead = DispatchSemaphore(value: 0)
    let outputEnded = DispatchSemaphore(value: 0)
    DispatchQueue.global(qos: .userInitiated).async {
        var lines = [String]()
        readSessionLines(from: pipe.fileHandleForReading) { line in
            lines.append(line)
            if line == "eclipse2:fixture" { invitationRead.signal() }
        }
        precondition(lines == ["eclipse2:fixture", limitLine, "READY"], "Unexpected session helper output")
        outputEnded.signal()
    }
    let writer = pipe.fileHandleForWriting
    writer.write(Data("eclipse2:".utf8))
    writer.write(Data("fixture\n".utf8))
    let arrivedWhileOpen = invitationRead.wait(timeout: .now() + 5)
    writer.write(Data((limitLine + "\n" + limitLine + "x\nREADY\n").utf8))
    writer.closeFile()
    precondition(arrivedWhileOpen == .success, "Invitation output was buffered while the pipe was open")
    precondition(outputEnded.wait(timeout: .now() + 5) == .success, "Session output reader did not finish")
}

func runSelfTests() {
    testSessionOutput()

    // stream args with bitrate: Mbps must become Kbps (20 → 20000)
    let a = streamArgs("192.168.1.1", "1920x1080", "60", "20", "Desktop")
    precondition(a == ["stream", "--resolution", "1920x1080", "--fps", "60",
                       "--bitrate", "20000", "--", "192.168.1.1", "Desktop"],
                 "streamArgs with bitrate failed")

    // stream args without bitrate
    let b = streamArgs("10.0.0.1", "1280x720", "30", "", "Desktop")
    precondition(b == ["stream", "--resolution", "1280x720", "--fps", "30",
                       "--", "10.0.0.1", "Desktop"],
                 "streamArgs without bitrate failed")

    // pair args
    let c = pairArgs("192.168.1.1")
    precondition(c == ["pair", "192.168.1.1"], "pairArgs failed")

    // bitrate conversions for all popup values
    for (mbps, kbps) in [("5", "5000"), ("10", "10000"), ("20", "20000"), ("40", "40000"), ("60", "60000"), ("80", "80000")] {
        let d = streamArgs("1.2.3.4", "1920x1080", "60", mbps, "Desktop")
        let bitIdx = d.firstIndex(of: "--bitrate")!
        let val = d[bitIdx + 1]
        precondition(val == kbps, "bitrate \(mbps)→\(val) expected \(kbps)")
    }

    // IPv4 validation
    precondition(validateIPv4("192.168.1.1"), "valid IPv4 rejected")
    precondition(validateIPv4("10.0.0.1"), "valid IPv4 rejected")
    precondition(validateIPv4("0.0.0.0"), "valid IPv4 rejected")
    precondition(validateIPv4("255.255.255.255"), "valid IPv4 rejected")
    precondition(!validateIPv4("999.1.1.1"), "invalid IPv4 accepted")
    precondition(!validateIPv4("hello"), "invalid IPv4 accepted")
    precondition(!validateIPv4(""), "empty accepted as IPv4")
    precondition(!validateIPv4("192.168.1"), "short IPv4 accepted")
    precondition(!validateIPv4("192.168.1.1.1"), "long IPv4 accepted")
    precondition(validateManualHost("192.168.1.1"), "manual address without a port rejected")
    precondition(validateManualHost("192.168.1.1:24060"), "manual address with port rejected")
    precondition(!validateManualHost("192.168.1.1:0"), "zero port accepted")
    precondition(!validateManualHost("192.168.1.1:65536"), "out-of-range port accepted")

    // Combined invitation line: origin, one ASCII space, one-time code
    let code43 = String(repeating: "A", count: 43)
    if let parsed = splitInviteLine("http://192.168.1.24:8080 " + code43) {
        precondition(parsed.origin == "http://192.168.1.24:8080" && parsed.code == code43,
                     "combined line split failed")
    } else {
        preconditionFailure("valid combined line rejected")
    }
    if let parsed = splitInviteLine("  http://192.168.1.24:8080 " + code43 + "  ") {
        precondition(parsed.origin == "http://192.168.1.24:8080" && parsed.code == code43,
                     "trimmed combined line split failed")
    } else {
        preconditionFailure("valid trimmed combined line rejected")
    }
    for bad in ["", " ", code43, "http://192.168.1.24:8080", "a  " + code43,
                "a " + code43 + " b", "a " + String(repeating: "A", count: 42),
                "a " + String(repeating: "A", count: 44), "a " + code43 + "!", "a\t" + code43] {
        precondition(splitInviteLine(bad) == nil, "bad line accepted: \(bad)")
    }
    precondition(hostLineLimit == 512, "host line limit changed")

    print("self-test OK")
    exit(0)
}

if CommandLine.arguments.contains("--self-test") {
    runSelfTests()
}

// MARK: - Entry

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.run()

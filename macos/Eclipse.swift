import Cocoa
import Darwin

// MARK: - Helpers

func validateIPv4(_ s: String) -> Bool {
    var addr = in_addr()
    return inet_pton(AF_INET, s, &addr) == 1
}

// The host dialog reads the helper's combined line bounded to this many bytes.
let hostLineLimit = 512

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

    var hostField: NSTextField!
    var resPopup: NSPopUpButton!
    var fpsPopup: NSPopUpButton!
    var bwPopup: NSPopUpButton!
    var appField: NSTextField!
    var statusLabel: NSTextField!
    var process: Process?
    private static let sunshineRuntime = Bundle.main.bundleURL
        .appendingPathComponent("Contents/Helpers/Sunshine.app/Contents/MacOS", isDirectory: true)
    private var invitationTask: Process?

    private var hostedInvitation: Process?
    private var hostedInvitationInput: FileHandle?
    private var hostedInvitationDetails: String?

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
        let w = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 460, height: 430),
                         styleMask: style, backing: .buffered, defer: false)
        w.title = "Eclipse"
        w.appearance = NSAppearance(named: .darkAqua)
        w.isReleasedWhenClosed = false

        guard let content = w.contentView else { w.center(); return w }

        // Row 0 — host label + field
        let hostLabel = makeLabel("Хост (IPv4)")
        hostField = makeField(placeholder: "192.168.1.1")
        let hostRow = makeRow(hostLabel, hostField)

        // Row 1 — resolution label + popup
        let resLabel = makeLabel("Разрешение")
        resPopup = NSPopUpButton(frame: .zero, pullsDown: false)
        resPopup.addItems(withTitles: ["1280x720", "1920x1080", "2560x1440", "3840x2160"])
        resPopup.selectItem(withTitle: "1920x1080")
        resPopup.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let resRow = makeRow(resLabel, resPopup)

        // Row 2 — fps label + popup
        let fpsLabel = makeLabel("Частота кадров")
        fpsPopup = NSPopUpButton(frame: .zero, pullsDown: false)
        fpsPopup.addItems(withTitles: ["30", "60", "120"])
        fpsPopup.selectItem(withTitle: "60")
        fpsPopup.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let fpsRow = makeRow(fpsLabel, fpsPopup)

        // Row 3 — bandwidth label + popup
        let bwLabel = makeLabel("Битрейт (Мбит/с)")
        bwPopup = NSPopUpButton(frame: .zero, pullsDown: false)
        bwPopup.addItems(withTitles: ["Авто", "5", "10", "20", "40", "60", "80"])
        bwPopup.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let bwRow = makeRow(bwLabel, bwPopup)

        // Row 4 — app name label + field
        let appLabel = makeLabel("Приложение")
        appField = makeField(text: "Desktop")
        let appRow = makeRow(appLabel, appField)

        // Row 5 — buttons
        let connectBtn = NSButton(title: "Подключить", target: self, action: #selector(startButton(_:)))
        connectBtn.bezelStyle = .rounded
        connectBtn.keyEquivalent = "\r"

        let pairBtn = NSButton(title: "Сопряжение", target: self, action: #selector(pairButton(_:)))
        pairBtn.bezelStyle = .rounded

        let stopBtn = NSButton(title: "Остановить", target: self, action: #selector(stopButton(_:)))
        stopBtn.bezelStyle = .rounded
        stopBtn.keyEquivalent = "\u{1b}"

        let btnRow = NSStackView(views: [connectBtn, pairBtn, stopBtn])
        btnRow.orientation = .horizontal
        btnRow.spacing = 8
        btnRow.distribution = .fillEqually

        let inviteBtn = NSButton(title: "Ввести код приглашения", target: self, action: #selector(resolveInvite(_:)))
        inviteBtn.bezelStyle = .rounded

        let hostBtn = NSButton(title: "Запустить Sunshine", target: self, action: #selector(startHost(_:)))
        hostBtn.bezelStyle = .rounded
        hostBtn.isHidden = !FileManager.default.isExecutableFile(
            atPath: Self.sunshineRuntime.appendingPathComponent("Sunshine").path)

        let createBtn = NSButton(title: "Создать приглашение", target: self, action: #selector(createInvite(_:)))
        createBtn.bezelStyle = .rounded
        createBtn.isHidden = hostBtn.isHidden
        let hostActions = NSStackView(views: [hostBtn, createBtn])
        hostActions.orientation = .horizontal
        hostActions.distribution = .fillEqually
        hostActions.isHidden = hostBtn.isHidden

        // Row 6 — status
        statusLabel = NSTextField(wrappingLabelWithString: "")
        statusLabel.isEditable = false
        statusLabel.isBordered = false
        statusLabel.drawsBackground = false
        statusLabel.textColor = .secondaryLabelColor

        // Row 7 — tunnel hint
        let hint = NSTextField(wrappingLabelWithString: "Создай приглашение для трансляции или вставь полученный код.")
        hint.isEditable = false
        hint.isBordered = false
        hint.drawsBackground = false
        hint.textColor = .tertiaryLabelColor
        hint.font = NSFont.systemFont(ofSize: 11)

        // Assemble stack
        let stack = NSStackView(views: [hostActions, inviteBtn, resRow, fpsRow, bwRow, appRow, hostRow, btnRow, statusLabel, hint])
        stack.orientation = .vertical
        stack.spacing = 10
        stack.edgeInsets = NSEdgeInsets(top: 20, left: 20, bottom: 20, right: 20)
        stack.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(stack)

        if let cv = w.contentView {
            NSLayoutConstraint.activate([
                stack.leadingAnchor.constraint(equalTo: cv.leadingAnchor),
                stack.trailingAnchor.constraint(equalTo: cv.trailingAnchor),
                stack.topAnchor.constraint(equalTo: cv.topAnchor),
                stack.bottomAnchor.constraint(equalTo: cv.bottomAnchor)
            ])
        }

        w.center()
        return w
    }

    private func makeLabel(_ text: String) -> NSTextField {
        let l = NSTextField(labelWithString: text)
        l.setContentHuggingPriority(.required, for: .horizontal)
        return l
    }

    private func makeField(placeholder: String? = nil, text: String? = nil) -> NSTextField {
        let f = NSTextField(string: text ?? "")
        f.placeholderString = placeholder
        f.setContentHuggingPriority(.defaultLow, for: .horizontal)
        return f
    }

    private func makeRow(_ label: NSTextField, _ control: NSView) -> NSStackView {
        let row = NSStackView(views: [label, control])
        row.orientation = .horizontal
        row.spacing = 6
        row.distribution = .fill
        return row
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
        if invitationLine.hasPrefix("eclipse1:") {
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
        guard let moonlight = findMoonlight(), let directory = try? streamingDataDirectory() else {
            setStatus("Не удалось подготовить Moonlight.")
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
        hostedInvitation = task
        hostedInvitationInput = input.fileHandleForWriting
        task.terminationHandler = { [weak self] child in
            DispatchQueue.main.async {
                guard let self, self.hostedInvitation === child else { return }
                let stopped = self.hostedInvitationInput == nil
                self.closeHostedInvitation()
                guard !stopped else { return }
                self.setStatus(child.terminationStatus == 0 ? "Подключение завершилось." :
                    "Прямое подключение не удалось. Проверь доступность UDP-порта хоста.")
            }
        }
        do {
            try task.run()
            try input.fileHandleForWriting.write(contentsOf: Data((invitation + "\n").utf8))
            setStatus("Устанавливаю прямое соединение…")
        } catch {
            if task.isRunning { task.terminate() }
            closeHostedInvitation()
            setStatus("Не удалось запустить интернет-подключение.")
            return
        }
        readSessionOutput(output, from: task) { owner, line in
            guard line == "READY" else { return }
            owner.setStatus("Прямое соединение установлено. Запускаю Moonlight…")
        }
    }

    @objc func startButton(_ sender: Any?) {
        let host = currentHost()
        guard validateIPv4(host) else { setStatus("Ошибка: недействительный IPv4-адрес"); return }
        guard let moonlight = findMoonlight() else { setStatus("В пакете Eclipse отсутствует компонент стрима."); return }

        let app = currentApp()
        guard !app.isEmpty else { setStatus("Введи название приложения в Sunshine."); return }
        let args = streamArgs(host, currentRes(), currentFps(), currentBw(), app)
        launch(moonlight, args: args, statusRunning: "Подключение к \(host)…")
    }

    @objc func pairButton(_ sender: Any?) {
        let host = currentHost()
        guard validateIPv4(host) else { setStatus("Ошибка: недействительный IPv4-адрес"); return }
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
        do {
            let host = try prepareSunshine()
            launch(host.executable.path, args: [host.config.path],
                   statusRunning: "Sunshine запущен. Для настройки открой https://localhost:47990.",
                   directoryOverride: host.directory, environment: host.environment, component: "Sunshine")
        } catch {
            setStatus("Не удалось подготовить Sunshine.")
        }
    }

    @objc private func createInvite(_ sender: Any?) {
        if let details = hostedInvitationDetails {
            showHostedInvitation(details)
            return
        }
        guard hostedInvitation == nil, invitationTask == nil, process == nil else {
            setStatus("Заверши текущий стрим перед созданием приглашения.")
            return
        }
        guard let host = try? prepareSunshine() else {
            setStatus("Не удалось подготовить Sunshine.")
            return
        }
        let task = Process()
        task.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/eclipse-direct")
        task.arguments = ["-host", "-sunshine", host.executable.path,
                          "-sunshine-config", host.config.path, "-sunshine-dir", host.directory.path]
        task.environment = host.environment
        let input = Pipe()
        let output = Pipe()
        task.standardInput = input
        task.standardOutput = output
        task.standardError = FileHandle.nullDevice
        hostedInvitation = task
        hostedInvitationInput = input.fileHandleForWriting
        task.terminationHandler = { [weak self] child in
            DispatchQueue.main.async {
                guard let self, self.hostedInvitation === child else { return }
                let stopped = self.hostedInvitationInput == nil
                self.closeHostedInvitation()
                guard !stopped else { return }
                if child.terminationStatus != 0 {
                    self.setStatus("Не удалось открыть прямое подключение. Проверь Sunshine, UPnP или IPv6.")
                }
            }
        }
        do {
            try task.run()
            setStatus("Проверяю доступность порта и запускаю Sunshine…")
        } catch {
            closeHostedInvitation()
            setStatus("Не удалось создать приглашение.")
            return
        }
        readSessionOutput(output, from: task) { owner, line in
            if line == "READY" {
                owner.hostedInvitationDetails = nil
                owner.setStatus("Гость подключился. Трансляция готова.")
            } else if line.hasPrefix("eclipse1:") {
                owner.hostedInvitationDetails = line
                owner.setStatus("Одноразовый код готов.")
                owner.showHostedInvitation(line)
            }
        }
    }

    private func readSessionOutput(_ output: Pipe, from task: Process,
                                   onLine: @escaping (AppDelegate, String) -> Void) {
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let reader = output.fileHandleForReading
            var line = Data()
            while let chunk = try? reader.read(upToCount: hostLineLimit), !chunk.isEmpty {
                for byte in chunk {
                    if byte == 10 {
                        let message = String(decoding: line, as: UTF8.self)
                        line.removeAll(keepingCapacity: true)
                        DispatchQueue.main.async {
                            guard let self, self.hostedInvitation === task,
                                  self.hostedInvitationInput != nil else { return }
                            onLine(self, message)
                        }
                    } else {
                        guard line.count < hostLineLimit else { return }
                        line.append(byte)
                    }
                }
            }
        }
    }

    private func showHostedInvitation(_ line: String) {
        let alert = NSAlert()
        alert.messageText = "Приглашение готово"
        alert.informativeText = "Скопируй приглашение и передай его гостю. Код действует пять минут и подходит для одного гостя."
        let field = NSTextField(string: line)
        field.frame = NSRect(x: 0, y: 0, width: 420, height: 24)
        field.isEditable = false
        field.isSelectable = true
        alert.accessoryView = field
        alert.window.initialFirstResponder = field
        alert.addButton(withTitle: "Копировать")
        alert.addButton(withTitle: "Оставить открытым")
        alert.addButton(withTitle: "Закрыть приглашение")
        switch alert.runModal() {
        case .alertFirstButtonReturn:
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(line, forType: .string)
            if hostedInvitationDetails == line {
                setStatus("Строка приглашения скопирована.")
            }
        case .alertThirdButtonReturn:
            closeHostedInvitation()
            setStatus("Приглашение закрыто.")
        default:
            break
        }
    }

    private func closeHostedInvitation() {
        hostedInvitationInput?.closeFile()
        hostedInvitationInput = nil
        hostedInvitationDetails = nil
        if hostedInvitation?.isRunning != true {
            hostedInvitation = nil
        }
    }

    @objc func stopButton(_ sender: Any?) {
        closeHostedInvitation()
        let task = invitationTask
        invitationTask = nil
        if task?.isRunning == true { task?.terminate() }
        terminateProcess()
        setStatus("Остановлено")
    }

    // MARK: Process Management

    private func launch(_ executable: String, args: [String], statusRunning: String,
                        directoryOverride: URL? = nil, environment: [String: String]? = nil,
                        component: String = "Moonlight") {
        guard process == nil, invitationTask == nil, hostedInvitation == nil else {
            setStatus("Дождись завершения текущего подключения.")
            return
        }

        let directory: URL
        do {
            directory = try directoryOverride ?? streamingDataDirectory()
        } catch {
            setStatus("Не удалось открыть папку настроек Eclipse.")
            return
        }

        let task = Process()
        task.executableURL = URL(fileURLWithPath: executable)
        task.arguments = args
        task.currentDirectoryURL = directory
        task.environment = environment
        task.standardOutput = FileHandle.nullDevice
        task.standardError = FileHandle.nullDevice

        task.terminationHandler = { [weak self] p in
            DispatchQueue.main.async {
                guard let self = self else { return }
                if self.process === p {
                    self.process = nil
                    if p.terminationReason == .uncaughtSignal {
                        self.setStatus("Подключение завершилось.")
                    } else if p.terminationStatus == 0 {
                        self.setStatus("\(component) завершил работу.")
                    } else {
                        self.setStatus("\(component) завершился с кодом \(p.terminationStatus).")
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

func runSelfTests() {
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

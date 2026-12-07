import Cocoa
import Darwin

// MARK: - Helpers

func validateIPv4(_ s: String) -> Bool {
    var addr = in_addr()
    return inet_pton(AF_INET, s, &addr) == 1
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
        if let mbps = Int(bw), [5, 10, 20, 40, 80].contains(mbps) {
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
        bwPopup.addItems(withTitles: ["Авто", "5", "10", "20", "40", "80"])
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
            atPath: Self.sunshineRuntime.appendingPathComponent("sunshine").path)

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
        let hint = NSTextField(wrappingLabelWithString: "Введи адрес ПК в локальной сети или уже настроенном туннеле.")
        hint.isEditable = false
        hint.isBordered = false
        hint.drawsBackground = false
        hint.textColor = .tertiaryLabelColor
        hint.font = NSFont.systemFont(ofSize: 11)

        // Assemble stack
        let stack = NSStackView(views: [hostRow, resRow, fpsRow, bwRow, appRow, btnRow, inviteBtn, hostActions, statusLabel, hint])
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
        guard invitationTask == nil, process == nil else { return }

        let alert = NSAlert()
        alert.messageText = "Приглашение Eclipse"
        alert.informativeText = "Введи адрес сигнального сервера и код от хоста."
        let form = NSView(frame: NSRect(x: 0, y: 0, width: 340, height: 84))
        let server = NSTextField(frame: NSRect(x: 0, y: 60, width: 340, height: 24))
        server.placeholderString = "Адрес сигнального сервера"
        let code = NSSecureTextField(frame: NSRect(x: 0, y: 30, width: 340, height: 24))
        code.placeholderString = "Код приглашения"
        let lan = NSButton(checkboxWithTitle: "Разрешить HTTP в тестовой локальной сети", target: nil, action: nil)
        lan.frame = NSRect(x: 0, y: 0, width: 340, height: 22)
        [server, code, lan].forEach(form.addSubview)
        server.nextKeyView = code
        code.nextKeyView = lan
        alert.accessoryView = form
        alert.window.initialFirstResponder = server
        alert.addButton(withTitle: "Принять")
        alert.addButton(withTitle: "Отмена")
        guard alert.runModal() == .alertFirstButtonReturn else { return }

        let origin = server.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        let invitation = code.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !origin.isEmpty, invitation.utf8.count == 43,
              invitation.utf8.allSatisfy({ (65...90).contains($0) || (97...122).contains($0) ||
                                        (48...57).contains($0) || $0 == 45 || $0 == 95 }) else {
            setStatus("Проверь адрес сервера и код приглашения.")
            return
        }

        let child = Process()
        child.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/eclipse-invite")
        child.arguments = ["join", "-server", origin] + (lan.state == .on ? ["-lan"] : [])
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
            try input.fileHandleForWriting.write(contentsOf: Data((invitation + "\n").utf8))
        } catch {
            if child.isRunning { child.terminate() }
            invitationTask = nil
            setStatus("Не удалось запустить проверку приглашения.")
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

    @objc private func startHost(_ sender: Any?) {
        guard process == nil, invitationTask == nil else { return }
        let runtime = Self.sunshineRuntime
        let sunshine = runtime.appendingPathComponent("sunshine")
        guard FileManager.default.isExecutableFile(atPath: sunshine.path) else {
            setStatus("В этой сборке отсутствует Sunshine.")
            return
        }
        let fm = FileManager.default
        do {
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
            launch(sunshine.path, args: [config.path],
                   statusRunning: "Sunshine запущен. Для настройки и PIN открой https://localhost:47990.",
                   directoryOverride: runtime.deletingLastPathComponent().appendingPathComponent("Resources"),
                   environment: environment, component: "Sunshine")
        } catch {
            setStatus("Не удалось подготовить настройки хоста Eclipse.")
        }
    }

    @objc private func createInvite(_ sender: Any?) {
        guard process?.executableURL == Self.sunshineRuntime.appendingPathComponent("sunshine"),
              process?.isRunning == true else {
            setStatus("Сначала запусти Sunshine.")
            return
        }
        if let details = hostedInvitationDetails {
            showHostedInvitation(details)
            return
        }
        guard hostedInvitation == nil else { return }

        let alert = NSAlert()
        alert.messageText = "Создать приглашение"
        alert.informativeText = "Введи IPv4 этого Mac в тестовой локальной сети. На этом адресе откроется сервер приглашений."
        let addressField = NSTextField(frame: NSRect(x: 0, y: 0, width: 340, height: 24))
        addressField.placeholderString = "Например, 192.168.1.24"
        alert.accessoryView = addressField
        alert.window.initialFirstResponder = addressField
        alert.addButton(withTitle: "Создать")
        alert.addButton(withTitle: "Отмена")
        guard alert.runModal() == .alertFirstButtonReturn else { return }

        let address = addressField.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard validateIPv4(address) else {
            setStatus("Проверь IPv4‑адрес этого Mac.")
            return
        }
        let task = Process()
        task.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/eclipse-invite")
        task.arguments = ["host", "-local", "-address", address]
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
                self.closeHostedInvitation()
            }
        }
        do {
            try task.run()
            setStatus("Создаю приглашение…")
        } catch {
            closeHostedInvitation()
            setStatus("Не удалось запустить сервер приглашений.")
            return
        }
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            var data = Data()
            while data.count < 44 {
                guard let chunk = try? output.fileHandleForReading.read(upToCount: 44 - data.count),
                      !chunk.isEmpty else { break }
                data.append(chunk)
                if data.last == 10 { break }
            }
            let code = String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            DispatchQueue.main.async {
                guard let self, self.hostedInvitation === task else { return }
                guard code.utf8.count == 43 else {
                    self.closeHostedInvitation()
                    self.setStatus("Не удалось создать приглашение. Проверь адрес и порт 8080.")
                    return
                }
                let details = "http://\(address):8080\n\(code)"
                self.hostedInvitationDetails = details
                self.setStatus("Одноразовый код готов.")
                self.showHostedInvitation(details)
            }
        }
    }

    private func showHostedInvitation(_ details: String) {
        let alert = NSAlert()
        alert.messageText = "Приглашение готово"
        alert.informativeText = "Передай адрес сервера и код гостю. HTTP предназначен только для теста в доверенной локальной сети."
        alert.addButton(withTitle: "Скопировать")
        alert.addButton(withTitle: "Оставить открытым")
        alert.addButton(withTitle: "Закрыть приглашение")
        switch alert.runModal() {
        case .alertFirstButtonReturn:
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(details, forType: .string)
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
        hostedInvitation = nil
    }

    @objc func stopButton(_ sender: Any?) {
        closeHostedInvitation()
        terminateProcess()
        setStatus("Остановлено")
    }

    // MARK: Process Management

    private func launch(_ executable: String, args: [String], statusRunning: String,
                        directoryOverride: URL? = nil, environment: [String: String]? = nil,
                        component: String = "Moonlight") {
        guard process == nil, invitationTask == nil else {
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
    for (mbps, kbps) in [("5", "5000"), ("10", "10000"), ("20", "20000"), ("40", "40000"), ("80", "80000")] {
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

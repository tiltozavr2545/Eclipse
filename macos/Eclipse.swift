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

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.regular)
        window = buildWindow()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationWillTerminate(_ notification: Notification) {
        terminateProcess()
    }

    // MARK: Window

    func buildWindow() -> NSWindow {
        let style: NSWindow.StyleMask = [.titled, .closable]
        let w = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 420, height: 340),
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
        let stack = NSStackView(views: [hostRow, resRow, fpsRow, bwRow, appRow, btnRow, statusLabel, hint])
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

    @objc func stopButton(_ sender: Any?) {
        terminateProcess()
        setStatus("Остановлено")
    }

    // MARK: Process Management

    private func launch(_ executable: String, args: [String], statusRunning: String) {
        guard process == nil else {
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
                    if p.terminationReason == .uncaughtSignal {
                        self.setStatus("Подключение завершилось.")
                    } else if p.terminationStatus == 0 {
                        self.setStatus("Moonlight завершил работу.")
                    } else {
                        self.setStatus("Moonlight завершился с кодом \(p.terminationStatus). Проверь адрес и сопряжение.")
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

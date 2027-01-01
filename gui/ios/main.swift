import UIKit

// GoVi for iPad: the govi editor engine embedded in a UIKit document-browser
// app. The system Files browser (UIDocumentBrowserViewController) is the root
// of every scene; picking a document opens it in-place in a full-screen
// editor whose GoviPadView drives the same libgovi C archive as the macOS app.

class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication,
                     didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        // The engine's built-in recovery directory (/var/tmp/vi.recover) is
        // outside the app sandbox; keep recovery files in the container.
        let recdir = NSHomeDirectory() + "/Library/vi.recover"
        recdir.withCString { GoviSetDefaultRecdir(UnsafeMutablePointer(mutating: $0)) }
        // iPadOS does not let an app write in $HOME itself, the top of its
        // container, but in Documents, which is also what Files shows. The
        // simulator allows both. So that is the home of the editor and the shell.
        let home = NSHomeDirectory() + "/Documents"
        home.withCString { GoviSetHome(UnsafeMutablePointer(mutating: $0)) }
        // Go takes the time for UTC unless it is told the zone.
        passTimeZone()
        NotificationCenter.default.addObserver(
            forName: .NSSystemTimeZoneDidChange, object: nil, queue: .main) { [weak self] _ in
            self?.passTimeZone()
        }
        // Interrupt poll: engine input runs on the main thread, so a long
        // :g/:s blocks the run loop and a ^C could never arrive. The engine
        // calls back periodically from inside such commands; pumping one
        // run-loop pass here lets a pending ^C press be delivered (and
        // forwarded to GoviInterrupt, which aborts the command). Other input
        // processed by the pump is queued by GoviPadView for afterwards.
        let poll: @convention(c) () -> Void = {
            RunLoop.current.run(mode: .default, before: Date())
        }
        GoviSetPollFunc(unsafeBitCast(poll, to: UnsafeMutableRawPointer.self))
        StartFolder.restore()
        ShellFolders.start()
        ShellOpen.start()
        // Automation hook: -startfolder stands in for the folder picker.
        let args = ProcessInfo.processInfo.arguments
        if let i = args.firstIndex(of: "-startfolder"), i + 1 < args.count {
            do {
                try StartFolder.choose(URL(fileURLWithPath: args[i + 1], isDirectory: true))
            } catch {
                NSLog("GOVI-STARTFOLDER: %@", error.localizedDescription)
            }
        }
        return true
    }

    private func passTimeZone() {
        NSTimeZone.resetSystemTimeZone() // it is cached
        let zone = NSTimeZone.system as NSTimeZone
        let data = zone.data
        data.withUnsafeBytes { bytes in
            (zone.abbreviation ?? "").withCString { abbr in
                GoviSetTimeZone(UnsafeMutableRawPointer(mutating: bytes.baseAddress), Int32(bytes.count),
                                UnsafeMutablePointer(mutating: abbr), Int32(zone.secondsFromGMT))
            }
        }
        NSLog("GOVI-TIMEZONE: %@, %d bytes", zone.name, data.count)
    }

    func application(_ application: UIApplication,
                     configurationForConnecting connectingSceneSession: UISceneSession,
                     options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let config = UISceneConfiguration(name: "Default", sessionRole: connectingSceneSession.role)
        config.delegateClass = SceneDelegate.self
        return config
    }
}

class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession,
               options connectionOptions: UIScene.ConnectionOptions) {
        guard let windowScene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: windowScene)
        window.rootViewController = DocumentBrowser()
        self.window = window
        window.makeKeyAndVisible()

        // Test/automation hook: `simctl launch ... -open /path` skips the
        // browser and opens the file directly (no security scope needed for
        // container paths). Each -open becomes a tab; -keys feeds the last
        // one opened.
        let args = ProcessInfo.processInfo.arguments
        var opens: [String] = []
        for (i, a) in args.enumerated() where a == "-open" && i + 1 < args.count {
            opens.append(args[i + 1])
        }
        if !opens.isEmpty {
            var keys: String?
            if let k = args.firstIndex(of: "-keys"), k + 1 < args.count {
                keys = args[k + 1]
            }
            for (i, path) in opens.enumerated() {
                openEditor(url: URL(fileURLWithPath: path), securityScoped: false,
                           keys: i == opens.count - 1 ? keys : nil)
            }
            return
        }
        EditRequests.endOld(except: connectionOptions.urlContexts
            .first { $0.url.scheme == EditRequests.scheme }?.url)
        for context in connectionOptions.urlContexts {
            openURL(context)
        }
    }

    func scene(_ scene: UIScene, openURLContexts URLContexts: Set<UIOpenURLContext>) {
        for context in URLContexts {
            openURL(context)
        }
    }

    // Files from the share extension are opened whenever the app comes
    // forward, so one is not lost if the extension could not open the app.
    func sceneDidBecomeActive(_ scene: UIScene) { openShared() }

    private func openShared() {
        for url in SharedInbox.take() {
            openEditor(url: url, securityScoped: false)
        }
    }

    // openURL handles a file handed to the app from outside the browser
    // ("Open in GoVi" from Files or another app).
    private func openURL(_ context: UIOpenURLContext) {
        if context.url.scheme == EditRequests.scheme {
            guard let (documents, keys) = EditRequests.take(context.url) else { return }
            // The first last: it ends up in front.
            for (i, url) in documents.enumerated().reversed() {
                openEditor(url: url, securityScoped: false, keys: i == 0 ? keys : nil)
            }
            return
        }
        guard context.url.isFileURL else {
            openShared() // SharedInbox.openURL; the app may be active already
            return
        }
        openEditor(url: context.url, securityScoped: context.options.openInPlace)
    }

    func openEditor(url: URL, securityScoped: Bool, keys: String? = nil) {
        guard let browser = window?.rootViewController as? DocumentBrowser else { return }
        browser.presentEditor(url: url, securityScoped: securityScoped, keys: keys)
    }
}

_ = UIApplicationMain(CommandLine.argc, CommandLine.unsafeArgv, nil,
                      NSStringFromClass(AppDelegate.self))

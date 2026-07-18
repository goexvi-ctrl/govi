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
        return true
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
        // container paths).
        let args = ProcessInfo.processInfo.arguments
        if let i = args.firstIndex(of: "-open"), i + 1 < args.count {
            var keys: String?
            if let k = args.firstIndex(of: "-keys"), k + 1 < args.count {
                keys = args[k + 1]
            }
            openEditor(url: URL(fileURLWithPath: args[i + 1]), securityScoped: false, keys: keys)
            return
        }
        for context in connectionOptions.urlContexts {
            openURL(context)
        }
    }

    func scene(_ scene: UIScene, openURLContexts URLContexts: Set<UIOpenURLContext>) {
        for context in URLContexts {
            openURL(context)
        }
    }

    // openURL handles a file handed to the app from outside the browser
    // ("Open in GoVi" from Files or another app).
    private func openURL(_ context: UIOpenURLContext) {
        guard context.url.isFileURL else { return }
        openEditor(url: context.url, securityScoped: context.options.openInPlace)
    }

    func openEditor(url: URL, securityScoped: Bool, keys: String? = nil) {
        guard let browser = window?.rootViewController as? DocumentBrowser else { return }
        browser.presentEditor(url: url, securityScoped: securityScoped, keys: keys)
    }
}

_ = UIApplicationMain(CommandLine.argc, CommandLine.unsafeArgv, nil,
                      NSStringFromClass(AppDelegate.self))

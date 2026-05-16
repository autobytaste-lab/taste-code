import Cocoa
import FlutterMacOS

final class TasteCodeDeepLinkBridge {
  static let shared = TasteCodeDeepLinkBridge()

  private var channel: FlutterMethodChannel?
  private var pendingLinks: [String] = []
  private var dartListening = false

  private init() {}

  func configure(binaryMessenger: FlutterBinaryMessenger) {
    let channel = FlutterMethodChannel(
      name: "tastecode/deeplink",
      binaryMessenger: binaryMessenger
    )
    self.channel = channel
    channel.setMethodCallHandler { [weak self] call, result in
      guard let self = self else {
        result([])
        return
      }
      switch call.method {
      case "listen":
        self.dartListening = true
        let links = self.pendingLinks
        self.pendingLinks.removeAll()
        result(links)
      default:
        result(FlutterMethodNotImplemented)
      }
    }
  }

  func handle(urlString: String) {
    let link = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !link.isEmpty else {
      return
    }
    DispatchQueue.main.async {
      guard self.dartListening, let channel = self.channel else {
        self.pendingLinks.append(link)
        return
      }
      channel.invokeMethod("onLink", arguments: link)
    }
  }
}

class MainFlutterWindow: NSWindow {
  override func awakeFromNib() {
    let flutterViewController = FlutterViewController()
    let windowFrame = self.frame
    self.contentViewController = flutterViewController
    self.setFrame(windowFrame, display: true)

    TasteCodeDeepLinkBridge.shared.configure(
      binaryMessenger: flutterViewController.engine.binaryMessenger
    )
    RegisterGeneratedPlugins(registry: flutterViewController)

    super.awakeFromNib()
  }
}

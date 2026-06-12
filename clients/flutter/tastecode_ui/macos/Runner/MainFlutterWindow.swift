import Cocoa
import AppKit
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


private func clipboardImagePayload() -> [String: Any]? {
  let pasteboard = NSPasteboard.general
  if let data = pasteboard.data(forType: .png), !data.isEmpty {
    return ["bytes": FlutterStandardTypedData(bytes: data), "mimeType": "image/png", "name": "clipboard-image.png"]
  }
  if let data = pasteboard.data(forType: .tiff), let image = NSImage(data: data),
     let tiff = image.tiffRepresentation,
     let bitmap = NSBitmapImageRep(data: tiff),
     let png = bitmap.representation(using: .png, properties: [:]), !png.isEmpty {
    return ["bytes": FlutterStandardTypedData(bytes: png), "mimeType": "image/png", "name": "clipboard-image.png"]
  }
  return nil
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
    let clipboardChannel = FlutterMethodChannel(
      name: "tastecode/clipboard",
      binaryMessenger: flutterViewController.engine.binaryMessenger
    )
    clipboardChannel.setMethodCallHandler { call, result in
      guard call.method == "readImage" else {
        result(FlutterMethodNotImplemented)
        return
      }
      result(clipboardImagePayload())
    }
    RegisterGeneratedPlugins(registry: flutterViewController)

    super.awakeFromNib()
  }
}

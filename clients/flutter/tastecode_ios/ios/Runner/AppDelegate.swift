import Flutter
import Security
import UniformTypeIdentifiers
import UIKit
import UserNotifications

@main
@objc class AppDelegate: FlutterAppDelegate, FlutterImplicitEngineDelegate {
  private var latestDeviceToken = ""
  private var pushResult: FlutterResult?

  override func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    if let controller = window?.rootViewController as? FlutterViewController {
      let channel = FlutterMethodChannel(
        name: "tastecode/ios_push",
        binaryMessenger: controller.binaryMessenger
      )
      channel.setMethodCallHandler { [weak self] call, result in
        guard call.method == "requestDeviceToken" else {
          result(FlutterMethodNotImplemented)
          return
        }
        self?.requestDeviceToken(result: result)
      }
      let secureStoreChannel = FlutterMethodChannel(
        name: "tastecode/secure_store",
        binaryMessenger: controller.binaryMessenger
      )
      secureStoreChannel.setMethodCallHandler { call, result in
        self.handleSecureStore(call: call, result: result)
      }
      let clipboardChannel = FlutterMethodChannel(
        name: "tastecode/clipboard",
        binaryMessenger: controller.binaryMessenger
      )
      clipboardChannel.setMethodCallHandler { call, result in
        guard call.method == "readImage" else {
          result(FlutterMethodNotImplemented)
          return
        }
        result(self.clipboardImagePayload())
      }
    }
    return super.application(application, didFinishLaunchingWithOptions: launchOptions)
  }

  func didInitializeImplicitFlutterEngine(_ engineBridge: FlutterImplicitEngineBridge) {
    GeneratedPluginRegistrant.register(with: engineBridge.pluginRegistry)
  }

  private func requestDeviceToken(result: @escaping FlutterResult) {
    if !latestDeviceToken.isEmpty {
      result(latestDeviceToken)
      return
    }
    pushResult = result
    UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .badge, .sound]) { granted, error in
      if let error = error {
        DispatchQueue.main.async {
          result(FlutterError(code: "push_permission", message: error.localizedDescription, details: nil))
        }
        return
      }
      guard granted else {
        DispatchQueue.main.async { result("") }
        return
      }
      DispatchQueue.main.async {
        UIApplication.shared.registerForRemoteNotifications()
      }
    }
  }

  override func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
    latestDeviceToken = deviceToken.map { String(format: "%02.2hhx", $0) }.joined()
    pushResult?(latestDeviceToken)
    pushResult = nil
  }

  override func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
    pushResult?(FlutterError(code: "push_registration", message: error.localizedDescription, details: nil))
    pushResult = nil
  }

  private func clipboardImagePayload() -> [String: Any]? {
    let pasteboard = UIPasteboard.general
    guard pasteboard.hasImages, let image = pasteboard.image, let data = image.pngData(), !data.isEmpty else {
      return nil
    }
    return ["bytes": FlutterStandardTypedData(bytes: data), "mimeType": "image/png", "name": "clipboard-image.png"]
  }

  private func handleSecureStore(call: FlutterMethodCall, result: @escaping FlutterResult) {
    guard let arguments = call.arguments as? [String: Any],
          let key = arguments["key"] as? String,
          !key.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
      result(FlutterError(code: "secure_store_args", message: "Missing secure store key.", details: nil))
      return
    }
    switch call.method {
    case "read":
      result(readSecureValue(key: key) ?? "")
    case "write":
      guard let value = arguments["value"] as? String else {
        result(FlutterError(code: "secure_store_args", message: "Missing secure store value.", details: nil))
        return
      }
      do {
        try writeSecureValue(key: key, value: value)
        result(nil)
      } catch {
        result(FlutterError(code: "secure_store_write", message: error.localizedDescription, details: nil))
      }
    case "delete":
      do {
        try deleteSecureValue(key: key)
        result(nil)
      } catch {
        result(FlutterError(code: "secure_store_delete", message: error.localizedDescription, details: nil))
      }
    default:
      result(FlutterMethodNotImplemented)
    }
  }

  private var secureStoreService: String {
    Bundle.main.bundleIdentifier.map { "\($0).secure_store" } ?? "com.autobytaste.tastecode.secure_store"
  }

  private func keychainQuery(key: String) -> [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: secureStoreService,
      kSecAttrAccount as String: key
    ]
  }

  private func readSecureValue(key: String) -> String? {
    var query = keychainQuery(key: key)
    query[kSecReturnData as String] = true
    query[kSecMatchLimit as String] = kSecMatchLimitOne
    var item: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &item)
    guard status == errSecSuccess, let data = item as? Data else {
      return nil
    }
    return String(data: data, encoding: .utf8)
  }

  private func writeSecureValue(key: String, value: String) throws {
    let data = Data(value.utf8)
    var query = keychainQuery(key: key)
    let status = SecItemCopyMatching(query as CFDictionary, nil)
    if status == errSecSuccess {
      let update: [String: Any] = [kSecValueData as String: data]
      let updateStatus = SecItemUpdate(query as CFDictionary, update as CFDictionary)
      guard updateStatus == errSecSuccess else {
        throw NSError(domain: NSOSStatusErrorDomain, code: Int(updateStatus))
      }
      return
    }
    query[kSecValueData as String] = data
    query[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
    let addStatus = SecItemAdd(query as CFDictionary, nil)
    guard addStatus == errSecSuccess else {
      throw NSError(domain: NSOSStatusErrorDomain, code: Int(addStatus))
    }
  }

  private func deleteSecureValue(key: String) throws {
    let status = SecItemDelete(keychainQuery(key: key) as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else {
      throw NSError(domain: NSOSStatusErrorDomain, code: Int(status))
    }
  }
}

import Flutter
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
}

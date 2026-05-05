import Foundation
import AVFoundation

func usage() -> Never {
    fputs("Usage: reframe9x16 <input> <output> [width] [height]\n", stderr)
    exit(2)
}

let args = CommandLine.arguments
if args.count < 3 { usage() }
let inputURL = URL(fileURLWithPath: args[1])
let outputURL = URL(fileURLWithPath: args[2])
let targetW = args.count > 3 ? Double(args[3])! : 1080.0
let targetH = args.count > 4 ? Double(args[4])! : 1920.0
let renderSize = CGSize(width: targetW, height: targetH)

if FileManager.default.fileExists(atPath: outputURL.path) {
    try FileManager.default.removeItem(at: outputURL)
}

let asset = AVURLAsset(url: inputURL)
let semaphore = DispatchSemaphore(value: 0)
var maybeError: Error?

Task {
    do {
        let tracks = try await asset.loadTracks(withMediaType: .video)
        guard let videoTrack = tracks.first else { throw NSError(domain: "reframe", code: 1, userInfo: [NSLocalizedDescriptionKey: "No video track"]) }
        let duration = try await asset.load(.duration)
        let naturalSize = try await videoTrack.load(.naturalSize)
        let preferredTransform = try await videoTrack.load(.preferredTransform)

        let transformed = CGRect(origin: .zero, size: naturalSize).applying(preferredTransform)
        let sourceSize = CGSize(width: abs(transformed.width), height: abs(transformed.height))
        let scale = max(renderSize.width / sourceSize.width, renderSize.height / sourceSize.height)
        let scaledSize = CGSize(width: sourceSize.width * scale, height: sourceSize.height * scale)
        let tx = (renderSize.width - scaledSize.width) / 2.0
        let ty = (renderSize.height - scaledSize.height) / 2.0

        let composition = AVMutableComposition()
        guard let compVideo = composition.addMutableTrack(withMediaType: .video, preferredTrackID: kCMPersistentTrackID_Invalid) else {
            throw NSError(domain: "reframe", code: 2, userInfo: [NSLocalizedDescriptionKey: "Could not create composition video track"])
        }
        try compVideo.insertTimeRange(CMTimeRange(start: .zero, duration: duration), of: videoTrack, at: .zero)

        let audioTracks = try await asset.loadTracks(withMediaType: .audio)
        if let audioTrack = audioTracks.first,
           let compAudio = composition.addMutableTrack(withMediaType: .audio, preferredTrackID: kCMPersistentTrackID_Invalid) {
            try? compAudio.insertTimeRange(CMTimeRange(start: .zero, duration: duration), of: audioTrack, at: .zero)
        }

        let instruction = AVMutableVideoCompositionInstruction()
        instruction.timeRange = CMTimeRange(start: .zero, duration: duration)
        let layerInstruction = AVMutableVideoCompositionLayerInstruction(assetTrack: compVideo)

        var finalTransform = preferredTransform
        // Move the oriented image origin to zero, then scale/fill and center-crop to 9:16.
        finalTransform = finalTransform.concatenating(CGAffineTransform(translationX: -transformed.minX, y: -transformed.minY))
        finalTransform = finalTransform.concatenating(CGAffineTransform(scaleX: scale, y: scale))
        finalTransform = finalTransform.concatenating(CGAffineTransform(translationX: tx, y: ty))
        layerInstruction.setTransform(finalTransform, at: .zero)
        instruction.layerInstructions = [layerInstruction]

        let videoComposition = AVMutableVideoComposition()
        videoComposition.renderSize = renderSize
        videoComposition.frameDuration = CMTime(value: 1, timescale: 30)
        videoComposition.instructions = [instruction]

        guard let exporter = AVAssetExportSession(asset: composition, presetName: AVAssetExportPresetHighestQuality) else {
            throw NSError(domain: "reframe", code: 3, userInfo: [NSLocalizedDescriptionKey: "Could not create export session"])
        }
        exporter.outputURL = outputURL
        exporter.outputFileType = .mp4
        exporter.videoComposition = videoComposition
        exporter.shouldOptimizeForNetworkUse = true

        await exporter.export()
        if exporter.status != .completed {
            throw exporter.error ?? NSError(domain: "reframe", code: 4, userInfo: [NSLocalizedDescriptionKey: "Export failed with status \(exporter.status.rawValue)"])
        }
        print("Created \(outputURL.path) (\(Int(targetW))x\(Int(targetH)))")
    } catch {
        maybeError = error
    }
    semaphore.signal()
}

semaphore.wait()
if let error = maybeError {
    fputs("Error: \(error.localizedDescription)\n", stderr)
    exit(1)
}

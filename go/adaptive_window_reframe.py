#!/usr/bin/env python3
"""Adaptive 9:16 smart reframe for desktop/window activity.

Tracks motion/UI activity and cursor, then dynamically changes the crop size so
active content fits the vertical frame instead of using a fixed center crop.
"""
from __future__ import annotations

import json
import math
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

import cv2
import numpy as np


def clamp(v, lo, hi):
    return max(lo, min(hi, v))


def weighted_center(boxes):
    if not boxes:
        return None
    total = sum(max(b[4], 1.0) for b in boxes)
    cx = sum((b[0] + b[2] / 2) * max(b[4], 1.0) for b in boxes) / total
    cy = sum((b[1] + b[3] / 2) * max(b[4], 1.0) for b in boxes) / total
    return cx, cy


def union_box(boxes):
    if not boxes:
        return None
    x0 = min(b[0] for b in boxes)
    y0 = min(b[1] for b in boxes)
    x1 = max(b[0] + b[2] for b in boxes)
    y1 = max(b[1] + b[3] for b in boxes)
    score = sum(max(b[4], 1.0) for b in boxes)
    return [x0, y0, x1 - x0, y1 - y0, score]


def detect_motion(gray, prev_gray):
    if prev_gray is None:
        return None, []
    delta = cv2.absdiff(gray, prev_gray)
    # Lower threshold catches typing/cursor/window UI changes in screen recordings.
    _, th = cv2.threshold(delta, 18, 255, cv2.THRESH_BINARY)
    th = cv2.dilate(th, cv2.getStructuringElement(cv2.MORPH_RECT, (9, 9)), iterations=2)
    th = cv2.morphologyEx(th, cv2.MORPH_CLOSE, cv2.getStructuringElement(cv2.MORPH_RECT, (15, 15)), iterations=1)
    contours, _ = cv2.findContours(th, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    h, w = gray.shape[:2]
    min_area = max(20, int(w * h * 0.00005))
    boxes = []
    for c in contours:
        x, y, bw, bh = cv2.boundingRect(c)
        area = bw * bh
        if area < min_area:
            continue
        # Ignore whole-frame flashes/scene cuts.
        if bw > w * 0.96 and bh > h * 0.96:
            continue
        score = float(cv2.contourArea(c) + area * 0.35)
        boxes.append([x, y, bw, bh, score])
    if not boxes:
        return None, []
    # Prefer clusters around the strongest UI activity rather than merging unrelated noise.
    boxes.sort(key=lambda b: b[4], reverse=True)
    strongest = boxes[0]
    sx, sy = strongest[0] + strongest[2]/2, strongest[1] + strongest[3]/2
    cluster = []
    for b in boxes[:12]:
        bx, by = b[0] + b[2]/2, b[1] + b[3]/2
        if abs(bx - sx) < w * 0.45 and abs(by - sy) < h * 0.55:
            cluster.append(b)
    return union_box(cluster or [strongest]), boxes


def detect_cursor(gray):
    blurred = cv2.GaussianBlur(gray, (3, 3), 0)
    edges = cv2.Canny(blurred, 80, 180)
    contours, _ = cv2.findContours(edges, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    h, w = gray.shape[:2]
    candidates = []
    min_area = max(8, int(w * h * 0.000012))
    max_area = max(160, int(w * h * 0.004))
    for c in contours:
        x, y, bw, bh = cv2.boundingRect(c)
        area = bw * bh
        if area < min_area or area > max_area:
            continue
        if bw < 3 or bh < 6 or bw > w * 0.14 or bh > h * 0.14:
            continue
        aspect = bw / max(bh, 1)
        if aspect < 0.07 or aspect > 3.4:
            continue
        pad = max(2, int(max(bw, bh) * 0.45))
        patch = gray[max(0, y-pad):min(h, y+bh+pad), max(0, x-pad):min(w, x+bw+pad)]
        if patch.size == 0:
            continue
        contrast = float(patch.max()) - float(patch.min())
        if contrast < 75:
            continue
        extent = cv2.contourArea(c) / max(area, 1)
        score = contrast * (1.45 - min(extent, 1.0)) * (1.0 + min(area, max_area)/max_area)
        candidates.append([x, y, bw, bh, score])
    if not candidates:
        return None
    return max(candidates, key=lambda b: b[4])


def crop_from_center_and_height(sw, sh, ratio, cx, cy, crop_h):
    crop_h = int(clamp(crop_h, 1, sh))
    crop_w = int(round(crop_h * ratio))
    if crop_w > sw:
        crop_w = sw
        crop_h = int(round(crop_w / ratio))
    x = int(round(cx - crop_w / 2))
    y = int(round(cy - crop_h / 2))
    x = int(clamp(x, 0, sw - crop_w))
    y = int(clamp(y, 0, sh - crop_h))
    return x, y, crop_w, crop_h


def choose_crop_height(sw, sh, ratio, action_box, current_h):
    # Default full-height crop for landscape - safe, less zoomed.
    max_h = sh
    min_h = max(720, int(sh * 0.42))
    if action_box is None:
        return max_h
    x, y, w, h, score = action_box
    # Fit the active UI with padding; larger box => zoom out, smaller action => zoom in.
    pad = 2.15
    needed_h = max(h * pad, (w / ratio) * pad)
    # Keep some screen context so desktop recordings remain readable.
    target_h = clamp(needed_h, min_h, max_h)
    return target_h


def mux_audio(ffmpeg, src, video_only, out):
    if not ffmpeg:
        shutil.move(str(video_only), str(out))
        return False
    cmd = [ffmpeg, '-y', '-i', str(video_only), '-i', str(src), '-map', '0:v:0', '-map', '1:a?', '-c:v', 'libx264', '-preset', 'veryfast', '-crf', '20', '-pix_fmt', 'yuv420p', '-c:a', 'aac', '-shortest', str(out)]
    r = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if r.returncode != 0:
        shutil.move(str(video_only), str(out))
        return False
    return True


def main():
    if len(sys.argv) < 3:
        print('usage: adaptive_window_reframe.py input.mov output.mp4 [width height]', file=sys.stderr)
        sys.exit(2)
    src = Path(sys.argv[1]).expanduser().resolve()
    out = Path(sys.argv[2]).expanduser().resolve()
    tw = int(sys.argv[3]) if len(sys.argv) > 3 else 1080
    th = int(sys.argv[4]) if len(sys.argv) > 4 else 1920
    ratio = tw / th

    cap = cv2.VideoCapture(str(src))
    if not cap.isOpened():
        raise SystemExit(f'Could not open {src}')
    sw = int(cap.get(cv2.CAP_PROP_FRAME_WIDTH) or 0)
    sh = int(cap.get(cv2.CAP_PROP_FRAME_HEIGHT) or 0)
    fps = float(cap.get(cv2.CAP_PROP_FPS) or 30.0)
    frame_count = int(cap.get(cv2.CAP_PROP_FRAME_COUNT) or 0)

    out.parent.mkdir(parents=True, exist_ok=True)
    tmpdir = Path(tempfile.mkdtemp(prefix='adaptive-window-reframe-'))
    video_only = tmpdir / 'video-only.mp4'
    writer = cv2.VideoWriter(str(video_only), cv2.VideoWriter_fourcc(*'mp4v'), fps, (tw, th))
    if not writer.isOpened():
        raise SystemExit('Could not open VideoWriter')

    sample_interval = 2
    smoothing_pos = 0.28
    smoothing_zoom = 0.16
    scale = min(1.0, 900.0 / max(sw, sh))
    prev_gray = None
    current_x, current_y = sw / 2, sh / 2
    target_x, target_y = current_x, current_y
    current_h = sh
    target_h = sh
    processed = sampled = motion_hits = cursor_hits = zoom_changes = 0
    last_action = None

    while True:
        ok, frame = cap.read()
        if not ok:
            break
        if processed % sample_interval == 0:
            sampled += 1
            small = cv2.resize(frame, (int(sw * scale), int(sh * scale))) if scale < 1 else frame
            gray = cv2.cvtColor(small, cv2.COLOR_BGR2GRAY)
            motion_box, motion_boxes = detect_motion(gray, prev_gray)
            cursor_box = detect_cursor(gray)
            action_boxes = []
            if motion_box is not None:
                # Motion/window activity is primary per user request.
                action_boxes.append([*motion_box[:4], motion_box[4] * 3.0])
                motion_hits += 1
            if cursor_box is not None:
                # Cursor helps locate activity, but should not dominate over window changes.
                action_boxes.append([*cursor_box[:4], cursor_box[4] * 0.65])
                cursor_hits += 1
            action_box = union_box(action_boxes)
            if action_box is not None:
                inv = 1.0 / scale
                action_src = [action_box[0]*inv, action_box[1]*inv, action_box[2]*inv, action_box[3]*inv, action_box[4]]
                cx, cy = weighted_center([action_src])
                target_x, target_y = cx, cy
                target_h = choose_crop_height(sw, sh, ratio, action_src, current_h)
                if abs(target_h - current_h) > sh * 0.035:
                    zoom_changes += 1
                last_action = 'window_motion' if motion_box is not None else 'cursor'
            prev_gray = gray

        # Dead-zone prevents tiny jitter. Adaptive zoom eases in/out.
        crop_x, crop_y, crop_w, crop_h = crop_from_center_and_height(sw, sh, ratio, current_x, current_y, current_h)
        if abs(target_x - current_x) > crop_w * 0.045:
            current_x += (target_x - current_x) * smoothing_pos
        if abs(target_y - current_y) > crop_h * 0.055:
            current_y += (target_y - current_y) * smoothing_pos
        current_h += (target_h - current_h) * smoothing_zoom
        crop_x, crop_y, crop_w, crop_h = crop_from_center_and_height(sw, sh, ratio, current_x, current_y, current_h)
        crop = frame[crop_y:crop_y+crop_h, crop_x:crop_x+crop_w]
        # AREA for zoom-out/downsample, CUBIC for zoom-in.
        interpolation = cv2.INTER_AREA if crop_h >= th else cv2.INTER_CUBIC
        writer.write(cv2.resize(crop, (tw, th), interpolation=interpolation))
        processed += 1

    writer.release()
    cap.release()
    ffmpeg = shutil.which('ffmpeg') or '/opt/homebrew/bin/ffmpeg'
    if not Path(ffmpeg).exists() and not shutil.which('ffmpeg'):
        ffmpeg = None
    audio = mux_audio(ffmpeg, src, video_only, out)
    shutil.rmtree(tmpdir, ignore_errors=True)
    print(json.dumps({
        'ok': True,
        'method': 'adaptive_window_activity_tracking_zoom',
        'input': str(src),
        'output': str(out),
        'source_width': sw,
        'source_height': sh,
        'target_width': tw,
        'target_height': th,
        'fps': round(fps, 3),
        'frame_count': frame_count,
        'frames_processed': processed,
        'sampled_frames': sampled,
        'window_motion_hits': motion_hits,
        'cursor_hits': cursor_hits,
        'zoom_adjustments': zoom_changes,
        'last_action': last_action,
        'audio_copied': audio,
    }, indent=2))


if __name__ == '__main__':
    main()

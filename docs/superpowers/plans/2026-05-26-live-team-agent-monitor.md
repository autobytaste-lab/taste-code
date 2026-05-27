# Live Team Agent Monitor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a live workforce monitor in `tastecode_ui` backed by Go runtime team/agent events streamed over WebSocket with RPC snapshot recovery.

**Architecture:** The Go runtime publishes normalized team monitor events into an in-process broker. The web layer exposes those events through a WebSocket endpoint and RPC snapshot remains authoritative. Flutter loads an initial snapshot, subscribes to live events, applies them through a reducer, and renders a live workforce monitor panel.

**Tech Stack:** Go runtime/webui, Flutter/Dart, JSON event models, WebSocket, existing TasteCode team/workforce status models.

---

## Tasks

1. Add Go monitor event types and JSON tests.
2. Add Go in-memory event broker and tests.
3. Publish runtime team/agent/tool lifecycle events.
4. Add WebSocket workforce event endpoint and tests.
5. Add Flutter workforce monitor event models and tests.
6. Add Flutter reducer and tests.
7. Add Flutter controller and tests.
8. Add Flutter monitor UI and widget tests.
9. Run Go/Flutter verification and manual smoke test.

## Notes

Implementation should start by verifying exact existing router, runtime injection, and Flutter state-management patterns before changing each area. Keep the broker as a live update mechanism only; snapshots remain authoritative.

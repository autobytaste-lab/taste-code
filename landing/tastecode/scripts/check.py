from pathlib import Path

root = Path(__file__).resolve().parents[1]
required = {
    "index.html": ["TasteCode TUI", "tastecode_ui", "TasteCode app simulator", "data-sim-tab=\"tui\"", "data-sim-pane=\"macos\"", "Server Control", "workspace-write", "Subscription plans", "Mobile companion", "LLM provider partner", "End user reviews", "Mobile UI introduction", "macOS feature introduction", "Real TUI startup reference", "Type a message below. Use /help for commands, /exit to quit.", "real macOS screen simulation", "Apple App Store", "Scan to download mobile", "QR code", "LLM provider support", "Qwen", "OpenAI", "Anthropic", "assets/logos/qwen.svg", "assets/logos/openai.svg", "assets/logos/anthropic.svg", "Stronger than a coding IDE assistant", "TasteCode advantage", "Typical coding IDE assistant", "TasteCode use cases", "Launch a new product from an idea", "Coordinate multi-agent engineering work", "Choose the right model for each task"],
    "styles.css": ["@keyframes", "pricing-card", "roadmap", "partner-cloud", "review-grid", "phone-frame", "macos-layout", "terminal-showcase", "screen-grid", "tui-startup", "app-store-badge", "qr-code", "download-section", "provider-support-grid", "provider-card", "routing-strip", "qwen-logo", "openai-logo", "anthropic-logo", "comparison-section", "compare-table", "strong-card", "use-case-section", "use-case-grid", "use-case-card", "app-simulator", "sim-window", "sim-tabs", "sim-pane", "review-sim-grid", "server-sim-grid"],
    "app.js": ["IntersectionObserver", "billingToggle", "selectSimulatorPane", "activitySteps", "data-sim-activity"],
}
for rel, needles in required.items():
    text = (root / rel).read_text()
    for needle in needles:
        if needle not in text:
            raise SystemExit(f"Missing {needle!r} in {rel}")
print("TasteCode landing page checks passed")

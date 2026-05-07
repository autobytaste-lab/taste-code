from pathlib import Path

root = Path(__file__).resolve().parents[1]
required = {
    "index.html": ["TasteCode TUI", "tastecode_ui", "Subscription plans", "Mobile companion", "LLM provider partner", "End user reviews", "Mobile UI introduction", "macOS feature introduction"],
    "styles.css": ["@keyframes", "pricing-card", "roadmap", "partner-cloud", "review-grid", "phone-frame", "macos-layout"],
    "app.js": ["IntersectionObserver", "billingToggle"],
}
for rel, needles in required.items():
    text = (root / rel).read_text()
    for needle in needles:
        if needle not in text:
            raise SystemExit(f"Missing {needle!r} in {rel}")
print("TasteCode landing page checks passed")

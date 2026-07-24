#!/usr/bin/env sh
set -eu

PLUGIN_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"

# Ensure gws is installed globally
if ! command -v gws &> /dev/null && ! command -v npx &> /dev/null; then
  echo "Error: Node.js and npm are required. Install via: brew install node"
  exit 1
fi

# Install @googleworkspace/cli if not present
if ! command -v gws &> /dev/null; then
  echo "Installing @googleworkspace/cli..."
  npm install -g @googleworkspace/cli
fi

# Verify installation
if ! command -v gws &> /dev/null; then
  echo "Error: Failed to install @googleworkspace/cli"
  exit 1
fi

echo "Google Workspace CLI plugin installed successfully!"
echo ""
echo "Next steps:"
echo "  1. Run 'gws auth setup' to authenticate with Google Workspace"
echo "  2. Enable the plugin in Tastecode UI"
echo "  3. Start using Google Workspace tools in chat"
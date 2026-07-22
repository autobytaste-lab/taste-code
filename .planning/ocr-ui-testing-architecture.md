# OCR-Driven UI Testing Architecture

## 1. Overview
A modular, hardware-agnostic testing system that uses **Visual AI (OCR)** to interact with desktop and browser applications. Instead of relying on fragile DOM selectors, this system "sees" the screen like a human does, locates UI elements via text recognition, and executes mouse/keyboard actions.

**Core Technology**: `baidu/Unlimited-OCR` (Hugging Face).

---

## 2. System Architecture

```mermaid
graph TD
    subgraph "Client (Test Runner)"
        A[Test Scenario DSL] --> B[State Manager]
        B --> C[Screenshot Capture]
        C --> D[Action Executor]
        D --> E[Assertion Engine]
    end

    subgraph "Network (HTTP/gRPC)"
        F[TCP/IP]
    end

    subgraph "OCR Service (Deployable Server)"
        G[API Gateway]
        G --> H[Image Preprocessing]
        H --> I[OCR Inference Engine]
        I --> J[Post-Processing & Filtering]
        J --> K[Result Response]
    end

    subgraph "Target Environment"
        L[(Browser / Desktop App)]
        C -.->|Screenshot| L
        D -.->|Mouse/Keyboard| L
        E -.->|Verify UI| L
    end

    C -->|Image Data| F
    F --> G
    K -->|Coordinates/JSON| F
    F --> D
```

### Component Breakdown

1.  **Test Runner (Client)**:
    *   Runs on the developer's machine.
    *   Uses Playwright (browser) or PyAutoGUI (desktop) for automation.
    *   Acts as a lightweight HTTP client to query the OCR service.
2.  **OCR Service (Server)**:
    *   A standalone, containerized API.
    *   Hosts the heavy `baidu/Unlimited-OCR` model.
    *   Exposes REST/gRPC endpoints to process screenshots and return structured UI data.
3.  **Target Environment**:
    *   The application under test (e.g., a local React app, a remote SaaS, or a desktop installer).

---

## 3. Deployment Strategy (Hardware Agnostic)

To support deployment on "other hardware" (e.g., a dedicated GPU testing server, a cloud VM, or a headless Linux build runner), the architecture strictly decouples the **inference logic** from the **automation logic**.

### A. Containerization (Docker)
The OCR service is distributed as a Docker image. This ensures consistent behavior regardless of the host OS.

#### `docker-compose.yml` (Example Setup)
```yaml
version: '3.8'

services:
  # The Test Runner (Client)
  tester:
    build: ./tester
    environment:
      - OCR_SERVICE_URL=http://ocr-service:8080
      - SCREENSHOT_INTERVAL_MS=500
    depends_on:
      - ocr-service
    # If testing desktop apps via Xvfb or VNC
    volumes:
      - ./screenshots:/app/screenshots

  # The OCR Service (Server)
  ocr-service:
    build: ./ocr-service
    ports:
      - "8080:8080"
    environment:
      - NVIDIA_VISIBLE_DEVICES=all # Automatically activates GPU if Docker is configured with NVIDIA runtime
      - MODEL_PATH=/models/baidu/Unlimited-OCR
    volumes:
      - ./models:/models
```

### B. Hardware Configuration Options

The service supports configuration via environment variables to adapt to different hardware:

| Feature | Configuration Variable | Description |
| :--- | :--- | :--- |
| **Inference Device** | `DEVICE=cuda:0` or `cpu` | Forces the model to use GPU or CPU. Auto-detected if omitted. |
| **Concurrency** | `MAX_BATCH_SIZE=4` | How many screenshots to process simultaneously (GPU optimization). |
| **Host Binding** | `HOST=0.0.0.0` | Allows access from other machines in the network (e.g., a CI runner). |
| **Model Cache** | `HF_HUB_CACHE` | Path to a shared volume where models can be pre-cached to reduce cold-start times. |

### C. Deployment Scenarios

1.  **Local Dev Machine**:
    *   Runs on local GPU.
    *   Docker Desktop handles network bridging.
2.  **Dedicated Testing Server (Headless)**:
    *   The server has a GPU (Nvidia RTX 3090/4090).
    *   Client runs on developer's laptop.
    *   Traffic goes over LAN (`http://192.168.1.50:8080`).
3.  **Cloud (CI/CD)**:
    *   Run on a GPU-enabled cloud instance (AWS p3, Lambda GPU).
    *   Client runs inside the CI pipeline (GitHub Actions, Jenkins).

---

## 4. Service API Specification

The OCR service provides a REST API for UI automation.

### Base URL: `/api/v1`

#### 1. Process Screenshot (`POST /ocr`)
Processes a raw screenshot and returns bounding boxes for all text.

*   **Input**: `multipart/form-data` (file: image.png)
*   **Response**:
    ```json
    {
      "status": "success",
      "width": 1920,
      "height": 1080,
      "objects": [
        {
          "text": "Sign In",
          "type": "button",
          "bbox": { "x": 800, "y": 400, "w": 100, "h": 40 },
          "confidence": 0.95
        }
      ]
    }
    ```

#### 2. Locate UI Element (`POST /locate`)
Searches for a specific text string and returns the best match coordinates.

*   **Input**: JSON
    ```json
    {
      "image": "base64...",
      "target": "Submit"
    }
    ```
*   **Response**:
    ```json
    {
      "found": true,
      "center": { "x": 900, "y": 500 }
    }
    ```

#### 3. Health Check (`GET /health`)
Returns device type (CPU/GPU), memory usage, and model version.

---

## 5. Test Runner Implementation

The client is a lightweight script (Python/TypeScript) that orchestrates the flow.

### Workflow Logic

1.  **Capture**: Take a screenshot of the target window.
2.  **Query**: Send image to `POST /locate` with the goal (e.g., "Find Login Button").
3.  **Act**: Receive coordinates $(x, y)$. Move mouse to $(x, y)$ and Click.
4.  **Verify**: Re-screenshot and verify the expected state.

### Example: Login Flow (`run_test.py`)

```python
import requests
import pyautogui
import time

OCR_HOST = "http://ocr-service:8080"

def find_and_click(text):
    # 1. Capture
    screenshot = pyautogui.screenshot()
    
    # 2. Query OCR Service
    # In a real implementation, convert screenshot to multipart/form-data
    response = requests.post(f"{OCR_HOST}/api/v1/locate", json={
        "target": text
    })
    
    data = response.json()
    if not data["found"]:
        raise Exception(f"Could not find: {text}")
    
    # 3. Act
    pyautogui.click(data["center"]["x"], data["center"]["y"])
    time.sleep(1)

# Execution
try:
    find_and_click("Sign In")
    find_and_click("Dashboard")
    print("Test Passed")
except Exception as e:
    print(f"Test Failed: {e}")
```

---

## 6. Safety & Controls

Since this system controls the mouse/keyboard, safety is paramount.

1.  **Safe Mode**:
    *   A "Kill Switch" script that instantly disables the mouse/keyboard hook in the runner.
    *   Default configuration to run only in "Windowed" mode, preventing actions on the system desktop if the browser is minimized.
2.  **Rate Limiting**:
    *   The OCR service should have a rate limit (e.g., 10 requests/sec) to prevent memory exhaustion on the inference server.
3.  **Validation**:
    *   Before sending coordinates to `pyautogui`, the client should verify the coordinates are within the target window bounds, preventing accidental clicks on the OS taskbar or menus.

---

## 7. Implementation Phases

### Phase 1: Infrastructure
1.  Set up the `baidu/Unlimited-OCR` Docker container.
2.  Configure Docker Compose for local testing.
3.  Verify GPU acceleration via `/health` endpoint.

### Phase 2: Browser Automation
1.  Build the Playwright client.
2.  Implement `clickText` and `fillInput` primitives.
3.  Write the first test scenario (e.g., "Login and Search").

### Phase 3: Desktop Automation
1.  Integrate PyAutoGUI.
2.  Handle "Active Window" detection.
3.  Implement window-scoping for coordinates (relative vs absolute).

### Phase 4: Advanced Features
1.  **Self-Healing**: If a text changes slightly, use the LLM to suggest a better label.
2.  **Visual Diff**: Compare "Current Screenshot" vs "Expected Screenshot" for regression testing.
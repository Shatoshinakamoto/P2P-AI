# P2P-AI-Nodes — Python Worker GUI

A simple GUI application for P2P-AI-Nodes workers that allows contributors to manage their GPU/CPU resources.

## Features

- View peer information (name, region, hardware type, VRAM, CPU cores)
- View loaded models (up to 2 per peer)
- Monitor network status (gateway connection, heartbeat)
- View performance metrics (VRAM usage, CPU load, temperature)
- Configure worker settings

## Usage

```bash
python src/gui/worker_gui.py
```

## Requirements

- Python 3.10+
- tkinter (standard library)

## Example

```python
from gui.worker_gui import WorkerGUI

app = WorkerGUI(node_name="my-gpu-node", gateway_url="http://localhost:8080")
app.run()
```

## License

Open source. See project LICENSE file.

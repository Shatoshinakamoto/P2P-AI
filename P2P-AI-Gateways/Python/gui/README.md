# P2P-AI-Gateways — Python Admin Dashboard GUI

A GUI application for P2P-AI-Gateways administrators to manage the P2P network.

## Features

- View peer nodes and their health status
- Manage clusters and peer assignments
- View model catalog and availability
- Monitor usage statistics and rate limits
- Configure gateway settings (cluster splits, apex VRAM threshold)

## Usage

```bash
python src/gui/admin_dashboard.py
```

## Requirements

- Python 3.10+
- tkinter (standard library)

## Example

```python
from gui.admin_dashboard import AdminDashboard

app = AdminDashboard()
app.run()
```

## License

Open source. See project LICENSE file.

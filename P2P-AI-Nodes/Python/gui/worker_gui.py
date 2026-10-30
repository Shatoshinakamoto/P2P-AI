#!/usr/bin/env python3
"""
P2P-AI-Nodes — Python Worker GUI

A GUI application for P2P-AI-Nodes workers that allows contributors to manage their GPU/CPU resources.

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
"""

import tkinter as tk
from tkinter import ttk, messagebox
import requests
import threading
import time
from typing import List, Dict, Optional


class WorkerGUI:
    """
    Worker GUI application for P2P-AI-Nodes workers.
    
    Provides a graphical interface for:
    - View peer information (name, region, hardware type, VRAM, CPU cores)
    - View loaded models (up to 2 per peer)
    - Monitor network status (gateway connection, heartbeat)
    - View performance metrics (VRAM usage, CPU load, temperature)
    - Configure worker settings
    """
    
    def __init__(self, node_name: str = "my-gpu-node", gateway_url: str = "http://localhost:8080",
                 tls_pin: str = "", compute_mode: str = "gpu", vram_gb: int = 24):
        self.node_name = node_name
        self.gateway_url = gateway_url
        self.tls_pin = tls_pin
        self.compute_mode = compute_mode
        self.vram_gb = vram_gb
        
        self.running = True
        self.online = False
        self.loaded_models: List[dict] = []
        self.stats = {
            "vram_used": 0,
            "cpu_load": 0,
            "temperature": 35,
            "active_jobs": 0,
            "heartbeat": None,
        }
        
        self.root = tk.Tk()
        self.root.title(f"P2P-AI-Nodes Worker — {node_name}")
        self.root.geometry("900x700")
        self.root.minsize(800, 600)
        
        self._setup_styles()
        self._build_ui()
    
    def _setup_styles(self):
        """Configure ttk styles for a modern look."""
        style = ttk.Style()
        style.theme_use("clam")
        
        style.configure("Title.TLabel", font=("Segoe UI", 14, "bold"))
        style.configure("Subtitle.TLabel", font=("Segoe UI", 11, "bold"))
        style.configure("Status.TLabel", font=("Segoe UI", 9))
        style.configure("Metric.TLabel", font=("Segoe UI", 10, "bold"))
        
        style.configure("Online.TLabel", foreground="#10b981")   # Green
        style.configure("Offline.TLabel", foreground="#ef4444")  # Red
        style.configure("Degraded.TLabel", foreground="#f59e0b")  # Amber
    
    def _build_ui(self):
        """Build the main UI layout."""
        main = ttk.Frame(self.root, padding="20")
        main.pack(fill=tk.BOTH, expand=True)
        
        # Title
        header = ttk.Frame(main)
        header.pack(fill=tk.X, pady=(0, 20))
        
        ttk.Label(header, text="P2P-AI-Nodes Worker", style="Title.TLabel").pack(side=tk.LEFT)
        ttk.Label(header, text=f"Node: {self.node_name}", style="Subtitle.TLabel").pack(side=tk.LEFT, padx=(20, 0))
        
        # Main content area with three columns
        content = ttk.Frame(main)
        content.pack(fill=tk.BOTH, expand=True)
        
        # Left column: Peer Info & Config
        left_col = ttk.Frame(content)
        left_col.pack(side=tk.LEFT, fill=tk.BOTH, expand=True, padx=(0, 10))
        
        self._build_peer_info_panel(left_col)
        
        # Middle column: Model Slots
        mid_col = ttk.Frame(content)
        mid_col.pack(side=tk.LEFT, fill=tk.BOTH, expand=True, padx=(0, 10))
        
        self._build_model_slots_panel(mid_col)
        
        # Right column: Performance Metrics
        right_col = ttk.Frame(content)
        right_col.pack(side=tk.LEFT, fill=tk.BOTH, expand=True)
        
        self._build_performance_panel(right_col)
        
        # Bottom: Log area
        log_frame = ttk.LabelFrame(main, text="Activity Log", padding="10")
        log_frame.pack(fill=tk.BOTH, expand=True, pady=(10, 0))
        
        self.log_text = tk.Text(log_frame, height=8, wrap=tk.WORD, font=("Consolas", 9))
        log_scroll = ttk.Scrollbar(log_frame, orient=tk.VERTICAL, command=self.log_text.yview)
        self.log_text.configure(yscrollcommand=log_scroll.set)
        self.log_text.pack(side=tk.LEFT, fill=tk.BOTH, expand=True)
        log_scroll.pack(side=tk.RIGHT, fill=tk.Y)
        
        self.log("Worker GUI initialized")
        self.log(f"Node: {self.node_name} | Mode: {self.compute_mode} | VRAM: {self.vram_gb}GB")
    
    def _build_peer_info_panel(self, parent):
        """Build the peer information panel."""
        frame = ttk.LabelFrame(parent, text="Peer Information", padding="15")
        frame.pack(fill=tk.X, pady=(0, 15))
        
        info_fields = [
            ("Peer ID", self.node_name),
            ("Region", "us-east"),
            ("Hardware Type", self.compute_mode.upper()),
            ("GPU Model", "NVIDIA RTX 4090 24GB" if self.compute_mode == "gpu" else "CPU-Only"),
            ("VRAM Total", f"{self.vram_gb} GB" if self.vram_gb > 0 else "N/A"),
            ("CPU Cores", "16"),
            ("RAM", f"{self.vram_gb * 2} GB" if self.vram_gb > 0 else "N/A"),
            ("OS", self.os_name),
        ]
        
        row = 0
        for label_text, value in info_fields:
            row_frame = ttk.Frame(frame)
            row_frame.pack(fill=tk.X, pady=2)
            
            ttk.Label(row_frame, text=f"{label_text}:", width=15, anchor="w").pack(side=tk.LEFT)
            ttk.Label(row_frame, text=str(value), font=("Segoe UI", 9, "bold")).pack(side=tk.LEFT, padx=(5, 0))
            row += 1
        
        # Status indicator
        status_frame = ttk.Frame(frame)
        status_frame.pack(fill=tk.X, pady=(10, 0))
        
        ttk.Label(status_frame, text="Connection Status:", font=("Segoe UI", 9, "bold")).pack(side=tk.LEFT)
        self.status_label = ttk.Label(status_frame, text="● DISCONNECTED", style="Offline.TLabel")
        self.status_label.pack(side=tk.LEFT, padx=(10, 0))
    
    def _build_model_slots_panel(self, parent):
        """Build the model slots management panel."""
        frame = ttk.LabelFrame(parent, text="Loaded Models (Max 2)", padding="15")
        frame.pack(fill=tk.BOTH, expand=True)
        
        # Slot 1
        slot1_frame = ttk.Frame(frame)
        slot1_frame.pack(fill=tk.X, pady=(0, 10))
        
        ttk.Label(slot1_frame, text="Slot 1:", font=("Segoe UI", 9, "bold")).pack(side=tk.LEFT)
        self.slot1_label = ttk.Label(slot1_frame, text="Empty", font=("Segoe UI", 9))
        self.slot1_label.pack(side=tk.LEFT, padx=(10, 0))
        
        ttk.Button(slot1_frame, text="Load Model", width=15,
                  command=lambda: self._add_model(0)).pack(side=tk.RIGHT, padx=(10, 0))
        ttk.Button(slot1_frame, text="Unload", width=10,
                  command=lambda: self._unload_model(0)).pack(side=tk.RIGHT)
        
        # Slot 2
        slot2_frame = ttk.Frame(frame)
        slot2_frame.pack(fill=tk.X)
        
        ttk.Label(slot2_frame, text="Slot 2:", font=("Segoe UI", 9, "bold")).pack(side=tk.LEFT)
        self.slot2_label = ttk.Label(slot2_frame, text="Empty", font=("Segoe UI", 9))
        self.slot2_label.pack(side=tk.LEFT, padx=(10, 0))
        
        ttk.Button(slot2_frame, text="Load Model", width=15,
                  command=lambda: self._add_model(1)).pack(side=tk.RIGHT, padx=(10, 0))
        ttk.Button(slot2_frame, text="Unload", width=10,
                  command=lambda: self._unload_model(1)).pack(side=tk.RIGHT)
    
    def _build_performance_panel(self, parent):
        """Build the performance metrics panel."""
        frame = ttk.LabelFrame(parent, text="Performance Metrics", padding="15")
        frame.pack(fill=tk.BOTH, expand=True)
        
        metrics = [
            ("VRAM Usage", "0%", "vram"),
            ("System RAM", "0%", "ram"),
            ("CPU Load", "0%", "cpu"),
            ("GPU Temp", "35°C", "temp"),
            ("Active Jobs", "0", "jobs"),
        ]
        
        self.metric_labels = {}
        for label_text, initial_value, key in metrics:
            row_frame = ttk.Frame(frame)
            row_frame.pack(fill=tk.X, pady=4)
            
            ttk.Label(row_frame, text=f"{label_text}:", width=15, font=("Segoe UI", 9, "bold")).pack(side=tk.LEFT)
            val_label = ttk.Label(row_frame, text=initial_value, font=("Segoe UI", 11, "bold"))
            val_label.pack(side=tk.LEFT)
            self.metric_labels[key] = val_label
    
    def _build_log_section(self, parent):
        """Build the log section."""
        pass  # Already built in _build_ui
    
    def log(self, message: str):
        """Add a message to the log."""
        timestamp = time.strftime("%H:%M:%S")
        self.log_text.insert(tk.END, f"[{timestamp}] {message}\n")
        self.log_text.see(tk.END)
        self.log_text.update_idletasks()
    
    def _add_model(self, slot_index: int):
        """Add a model to the specified slot."""
        model_name = simpledialog.askstring("Load Model", "Enter model name (e.g., llama3.1:8b):")
        if model_name:
            if slot_index == 0:
                self.slot1_label.config(text=model_name, foreground="green")
            else:
                self.slot2_label.config(text=model_name, foreground="green")
            self.log(f"Loaded model '{model_name}' into slot {slot_index + 1}")
    
    def _unload_model(self, slot_index: int):
        """Unload model from the specified slot."""
        if slot_index == 0:
            self.slot1_label.config(text="Empty", foreground="gray")
        else:
            self.slot2_label.config(text="Empty", foreground="gray")
        self.log(f"Unloaded model from slot {slot_index + 1}")
    
    def run(self):
        """Run the GUI main loop."""
        self.root.mainloop()
    
    def stop(self):
        """Stop the GUI application."""
        self.running = False
        self.root.quit()
        self.root.destroy()


if __name__ == "__main__":
    app = WorkerGUI(node_name="my-gpu-node", gateway_url="http://localhost:8080")
    app.run()
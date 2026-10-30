#!/usr/bin/env python3
"""
P2P-AI-Gateways — Python Admin Dashboard GUI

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
"""

import tkinter as tk
from tkinter import ttk, messagebox, simpledialog
import tkinter.font as tkfont
import time
from typing import List, Dict, Optional


class AdminDashboard:
    """
    Admin dashboard GUI for P2P-AI-Gateways administrators to manage the P2P network.
    
    Provides a graphical interface for:
    - View peer nodes and their health status
    - Manage clusters and peer assignments
    - View model catalog and availability
    - Monitor usage statistics and rate limits
    - Configure gateway settings (cluster splits, apex VRAM threshold)
    """
    
    def __init__(self):
        self.root = tk.Tk()
        self.root.title("P2P-AI-Gateways Admin Dashboard")
        self.root.geometry("1200x800")
        self.root.minsize(1000, 700)
        
        # Sample data (in real implementation, this comes from API calls)
        self.peers = [
            {"name": "atlas-rtx4090-node1", "type": "GPU", "vram_gb": "24 GB", "status": "Online", "cluster": "GPU Cluster 1"},
            {"name": "kronos-h100-node2", "type": "GPU", "vram_gb": "80 GB", "status": "Online", "cluster": "Apex Cluster"},
            {"name": "valkyrie-epyc-node3", "type": "CPU", "ram_gb": "256 GB", "status": "Online", "cluster": "CPU Cluster"},
            {"name": "helios-4090-node4", "type": "GPU", "vram_gb": "24 GB", "status": "Degraded", "cluster": "GPU Cluster 1"},
        ]
        
        self.clusters = [
            {"name": "Apex Aggregator Cluster", "type": "Apex", "min_vram_gb": "64 GB", "peers": 2, "online": 2},
            {"name": "Primary GPU Cluster", "type": "GPU", "min_vram_gb": "24 GB", "peers": 5, "online": 4},
            {"name": "CPU Edge Cluster", "type": "CPU", "min_ram_gb": "64 GB", "peers": 3, "online": 3},
        ]
        
        self.models = [
            {"name": "llama3.1:8b", "vram_gb": "8 GB", "peers": 3, "status": "Available"},
            {"name": "llama3.1:70b", "vram_gb": "40 GB", "peers": 2, "status": "Available"},
            {"name": "qwen2.5:32b", "vram_gb": "20 GB", "peers": 1, "status": "Available"},
        ]
        
        self._build_ui()
    
    def _build_ui(self):
        """Build the main UI layout."""
        main = ttk.Frame(self.root, padding="10")
        main.pack(fill=tk.BOTH, expand=True)
        
        # Title bar
        title_frame = ttk.Frame(main)
        title_frame.pack(fill=tk.X, pady=(0, 20))
        
        ttk.Label(title_frame, text="P2P-AI-Gateways Admin Dashboard", 
                 font=("Segoe UI", 16, "bold")).pack(side=tk.LEFT)
        ttk.Button(title_frame, text="Refresh", command=self._refresh).pack(side=tk.RIGHT)
        
        # Notebook for tabbed interface
        notebook = ttk.Notebook(main)
        notebook.pack(fill=tk.BOTH, expand=True, pady=(10, 0))
        
        # Dashboard tab
        self._build_dashboard_tab(notebook)
        
        # Peers tab
        self._build_peers_tab(notebook)
        
        # Clusters tab
        self._build_clusters_tab(notebook)
        
        # Models tab
        self._build_models_tab(notebook)
        
        # Settings tab
        self._build_settings_tab(notebook)
        
        # Status bar
        status_frame = ttk.Frame(main)
        status_frame.pack(fill=tk.X, pady=(10, 0))
        
        self.status_var = tk.StringVar(value="Gateway: Online | 12 Peers Online | 45 Active Jobs")
        ttk.Label(status_frame, textvariable=self.status_var, font=("Segoe UI", 9)).pack(side=tk.LEFT)
    
    def _build_dashboard_tab(self, notebook):
        """Build the dashboard tab with summary statistics."""
        tab = ttk.Frame(notebook)
        notebook.add(tab, text="Dashboard")
        
        # Stats cards
        stats_frame = ttk.Frame(tab)
        stats_frame.pack(fill=tk.X, pady=10)
        
        stats = [
            ("Total Peers", "12", "8 Online"),
            ("GPU Peers", "9", "6 Online"),
            ("CPU Peers", "3", "2 Online"),
            ("Total VRAM", "384 GB", "320 GB Available"),
            ("Total RAM", "768 GB", "512 GB Available"),
            ("Active Jobs", "12", "4 Running"),
        ]
        
        for i, (label, value, sub) in enumerate(stats):
            card = ttk.Frame(stats_frame)
            card.grid(row=i // 3, column=i % 3, padx=10, pady=10, sticky="nsew")
            
            ttk.Label(card, text=label, font=("Segoe UI", 9, "bold")).pack(anchor=tk.W, padx=10, pady=(10, 5))
            ttk.Label(card, text=value, font=("Segoe UI", 24, "bold")).pack(anchor=tk.W, padx=10)
            ttk.Label(card, text=sub, font=("Segoe UI", 9)).pack(anchor=tk.W, padx=10, pady=(0, 10))
        
        stats_frame.columnconfigure(i % 3, weight=1)
        
        # Recent activity
        activity_frame = ttk.LabelFrame(tab, text="Recent Activity", padding="10")
        activity_frame.pack(fill=tk.BOTH, expand=True, pady=10)
        
        activities = [
            "Peer 'atlas-rtx4090-node1' joined the network",
            "Model 'llama3.1:70b' loaded on 'kronos-h100-node2'",
            "Peer 'helios-4090-node4' status changed to Degraded",
            "Cluster 'Apex Aggregator Cluster' rebalanced",
        ]
        
        for activity in activities:
            row = ttk.Frame(activity_frame)
            row.pack(fill=tk.X, pady=2)
            ttk.Label(row, text="●", style="Accent.TLabel").pack(side=tk.LEFT, padx=(0, 5))
            ttk.Label(row, text=activity, font=("Segoe UI", 9)).pack(side=tk.LEFT)
    
    def _build_peers_tab(self, notebook):
        """Build the peers management tab."""
        tab = ttk.Frame(notebook)
        notebook.add(tab, text="Peers")
        
        # Toolbar
        toolbar = ttk.Frame(tab)
        toolbar.pack(fill=tk.X, pady=5)
        
        ttk.Button(toolbar, text="Refresh", command=self._refresh_peers).pack(side=tk.LEFT, padx=5)
        ttk.Button(toolbar, text="Enroll Peer", command=self._enroll_peer).pack(side=tk.LEFT, padx=5)
        
        # Peers table
        columns = ("name", "type", "vram", "status", "cluster", "models")
        self.peers_tree = ttk.Treeview(tab, columns=columns, show="headings", height=15)
        
        self.peers_tree.heading("name", text="Peer Name")
        self.peers_tree.heading("type", text="Type")
        self.peers_tree.heading("vram", text="VRAM")
        self.peers_tree.heading("status", text="Status")
        self.peers_tree.heading("cluster", text="Cluster")
        self.peers_tree.heading("models", text="Models")
        
        for col in columns:
            self.peers_tree.column(col, width=150)
        
        self.peers_tree.pack(fill=tk.BOTH, expand=True, padx=10, pady=10)
        
        # Populate with sample data
        for peer in self.peers:
            self.peers_tree.insert("", tk.END, values=(
                peer["name"], peer["type"], peer["vram_gb"], peer["status"], 
                peer["cluster"], f"{peer['models']}/2"
            ))
    
    def _build_models_tab(self, notebook):
        """Build the models management tab."""
        tab = ttk.Frame(notebook)
        notebook.add(tab, text="Models")
        
        # Toolbar
        toolbar = ttk.Frame(tab)
        toolbar.pack(fill=tk.X, pady=5)
        
        ttk.Button(toolbar, text="Add Model", command=self._add_model).pack(side=tk.LEFT, padx=5)
        
        # Models table
        columns = ("name", "tag", "vram", "ram", "tier", "peers")
        self.models_tree = ttk.Treeview(tab, columns=columns, show="headings", height=15)
        
        self.models_tree.heading("name", text="Model Name")
        self.models_tree.heading("tag", text="Tag")
        self.models_tree.heading("vram", text="VRAM Required")
        self.models_tree.heading("ram", text="RAM Required")
        self.models_tree.heading("tier", text="Tier")
        self.models_tree.heading("peers", text="Available Peers")
        
        for col in columns:
            self.models_tree.column(col, width=150)
        
        self.models_tree.pack(fill=tk.BOTH, expand=True, padx=10, pady=10)
        
        # Populate with sample data
        for model in self.models:
            self.models_tree.insert("", tk.END, values=(
                model["name"], model["tag"], model["vram_gb"], 
                model.get("ram_gb", "-"), model.get("tier", "standard"),
                model["peers"]
            ))
    
    def _build_settings_tab(self, notebook):
        """Build the settings tab."""
        tab = ttk.Frame(notebook)
        notebook.add(tab, text="Settings")
        
        # Gateway settings
        settings_frame = ttk.LabelFrame(tab, text="Gateway Settings", padding="20")
        settings_frame.pack(fill=tk.X, padx=20, pady=20)
        
        settings_list = [
            ("Max Clusters Per Request", "3", "Maximum clusters per request"),
            ("Apex Min VRAM (GB)", "64", "Minimum VRAM for apex cluster peers"),
            ("Shard Wire Compression", "zstd-json-binary", "Compression format"),
            ("Max Models Per Peer", "2", "Maximum models loaded per peer"),
            ("Enable CPU Offload Cluster", "true", "Enable CPU-only peers for offload"),
        ]
        
        for i, (label, default, desc) in enumerate(settings):
            row_frame = ttk.Frame(settings_frame)
            row_frame.pack(fill=tk.X, pady=5)
            
            ttk.Label(row_frame, text=f"{label}:", width=25, font=("Segoe UI", 9, "bold")).pack(side=tk.LEFT)
            entry = ttk.Entry(row_frame, width=40)
            entry.insert(0, default)
            entry.pack(side=tk.LEFT, padx=(10, 0))
            ttk.Label(row_frame, text=desc, font=("Segoe UI", 9)).pack(side=tk.LEFT, padx=(10, 0))
    
    def _refresh(self):
        """Refresh all data."""
        self.log("Refreshing dashboard data...")
        self.root.after(500, lambda: self.log("Data refreshed successfully"))
    
    def _refresh_peers(self):
        """Refresh peers list."""
        self.log("Refreshing peers...")
    
    def _enroll_peer(self):
        """Enroll a new peer."""
        node_name = simpledialog.askstring("Enroll Peer", "Enter peer hostname:")
        if node_name:
            kind = simpledialog.askstring("Hardware Type", "Enter hardware type (gpu/cpu/hybrid):")
            vram_gb = simpledialog.askstring("GPU VRAM (GB)", "Enter GPU VRAM in GB:")
            self.log(f"Enrolling peer '{node_name}' with {vram_gb}GB VRAM...")
    
    def _create_cluster(self):
        """Create a new cluster."""
        name = simpledialog.askstring("Create Cluster", "Enter cluster name:")
        if name:
            kind = simpledialog.askstring("Cluster Type", "Enter cluster type (gpu/cpu):")
            min_vram = simpledialog.askstring("Min VRAM (GB)", "Enter minimum VRAM in GB:")
            self.log(f"Creating cluster '{name}' ({kind}) with min VRAM {vram_gb}GB...")
    
    def _rebalance(self):
        """Rebalance clusters."""
        self.log("Rebalancing peers across clusters...")
        self.root.after(1000, lambda: self.log("Rebalancing complete"))
    
    def _add_model(self):
        """Add a new model to the catalog."""
        name = simpledialog.askstring("Add Model", "Enter model name:")
        if name:
            tag = simpledialog.askstring("Model Tag", "Enter model tag (e.g., llama3.1:8b):")
            vram_gb = simpledialog.askstring("VRAM (GB)", "Enter VRAM required in GB:")
            self.log(f"Adding model '{name}' ({tag}) with {vram_gb}GB VRAM requirement...")
    
    def run(self):
        """Run the GUI application."""
        self.root.mainloop()
    
    def stop(self):
        """Stop the GUI application."""
        self.root.quit()
        self.root.destroy()


if __name__ == "__main__":
    app = AdminDashboard()
    app.run()
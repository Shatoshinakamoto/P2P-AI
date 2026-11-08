#!/usr/bin/env python3
"""P2P-AI node config + status GUI (tkinter, stdlib only). Works with node.json of ANY language implementation.

Inputs: path to node.json (arg or file dialog); node status server (http://127.0.0.1:8081/status) for live view.
Security: validates with the same rules as the daemon before saving (CWE-20); the status poll only talks to loopback;
the GUI never shows or stores the identity key; no remote control endpoint exists (view/edit config only).
"""
import json
import os
import sys
import tkinter as tk
import urllib.request
from tkinter import filedialog, messagebox, ttk

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
from p2pnode import config  # noqa: E402

FIELDS = [("node_name", "str"), ("gateway_url", "str"), ("gateway_id", "str"), ("gateway_public_key_hex", "str"),
          ("ollama_url", "str"), ("ollama_allow_remote", "bool"), ("mode", "mode"), ("max_loaded_models", "int"), ("allowed_models", "list"),
          ("allow_pull", "bool"), ("max_context_tokens", "int"), ("max_output_tokens", "int"), ("max_gpu_util_pct", "float"),
          ("max_cpu_util_pct", "float"), ("max_temp_c", "float"), ("max_ram_util_pct", "float"), ("rate_limit_per_min", "int"),
          ("max_concurrent_jobs", "int"), ("compress_results", "bool"), ("status_listen", "str")]


class App(tk.Tk):
    def __init__(self, path=None):
        super().__init__()
        self.title("P2P-AI Node")
        self.path = path or filedialog.askopenfilename(title="node.json", filetypes=[("JSON", "*.json")])
        self.cfg = json.load(open(self.path, encoding="utf-8")) if self.path and os.path.exists(self.path) else dict(config.DEFAULTS)
        self.vars = {}
        f = ttk.Frame(self, padding=8)
        f.pack(fill="both", expand=True)
        for r, (k, t) in enumerate(FIELDS):
            ttk.Label(f, text=k).grid(row=r, column=0, sticky="w")
            v = tk.BooleanVar() if t == "bool" else tk.StringVar()
            val = self.cfg.get(k, config.DEFAULTS.get(k))
            v.set(val if t == "bool" else (",".join(val) if t == "list" else str(val)))
            w = ttk.Combobox(f, textvariable=v, values=config.MODES, state="readonly") if t == "mode" else \
                ttk.Checkbutton(f, variable=v) if t == "bool" else ttk.Entry(f, textvariable=v, width=50)
            w.grid(row=r, column=1, sticky="we")
            self.vars[k] = (v, t)
        ttk.Button(f, text="Save", command=self.save).grid(row=len(FIELDS), column=0)
        self.status = tk.StringVar(value="status: -")
        ttk.Label(f, textvariable=self.status, wraplength=500).grid(row=len(FIELDS) + 1, column=0, columnspan=2)
        self.after(1000, self.poll)

    def collect(self):
        out = dict(self.cfg)
        for k, (v, t) in self.vars.items():
            x = v.get()
            out[k] = bool(x) if t == "bool" else int(x) if t == "int" else float(x) if t == "float" else \
                [s.strip() for s in x.split(",") if s.strip()] if t == "list" else x
        return out

    def save(self):
        try:
            cfg = self.collect()
            config.parse(json.dumps(cfg))  # SECURITY: reject invalid config before it reaches disk
        except (ValueError, config.ConfigError) as e:
            messagebox.showerror("Invalid", str(e))
            return
        with open(self.path, "w", encoding="utf-8") as fh:
            json.dump(cfg, fh, indent=2)
        messagebox.showinfo("Saved", "Restart the node to apply.")

    def poll(self):
        try:
            host = self.vars["status_listen"][0].get()
            if host.startswith(("127.0.0.1", "localhost")):
                with urllib.request.urlopen("http://%s/status" % host, timeout=1) as r:
                    s = json.loads(r.read())
                self.status.set("registered=%s loaded=%s jobs=%s" % (s["registered"], s["loaded"], s["active_jobs"]))
        except Exception:
            self.status.set("status: node not running")
        self.after(2000, self.poll)


if __name__ == "__main__":
    App(sys.argv[1] if len(sys.argv) > 1 else None).mainloop()

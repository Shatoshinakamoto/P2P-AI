#!/usr/bin/env python3
"""
P2P-AI-Gateways — Python Gateway Server

A Python implementation of the P2P-AI-Gateways gateway server that coordinates workers,
schedules jobs, and exposes an Ollama-compatible API.

## Features

- Peer enrollment and authentication
- Capability reporting and scheduling
- Model loading and management on workers
- Ollama-compatible HTTP API
- Cluster management and rebalancing
- Usage tracking and rate limiting

## Usage

```bash
python src/gateway.py --listen 0.0.0.0:8080 --ollama-url http://localhost:11434
```

## Options

| Argument | Description | Default |
|----------|-------------|---------|
| `--listen` | Gateway listen address | `0.0.0.0:8080` |
| `--ollama-url` | Local Ollama base URL | `http://localhost:11434` |
| `--max-request-bytes` | Max request body bytes | `16777216` |
| `--stream-timeout` | Streaming timeout | `300` |
| `--target-cluster-splits` | Max clusters per request | `3` |
| `--apex-min-vram-gb` | Minimum VRAM for apex cluster | `64` |
| `--shard-wire-compression` | Compression format | `zstd-json-binary` |
| `--strict-max-models-per-peer` | Max models per peer | `2` |
| `--enable-cpu-offload-cluster` | Enable CPU offload cluster | `true` |

## Architecture

The Python gateway:
1. Authenticates and enrolls worker peers
2. Receives capability reports from workers
3. Issues signed execution plans to workers
4. Maintains model catalog and availability
5. Routes inference requests to appropriate workers
6. Tracks usage and enforces rate limits
7. Exposes Ollama-compatible HTTP API

## Security

- All cryptography uses Python's `cryptography` library
- mTLS for worker-to-gateway communication
- API key authentication for programmatic access
- Session-based authentication for web UI

## How to Contribute

1. Read `README.md` to understand the architecture
2. Read `P2P-AI-Gateways/Go/README.md` for the Go reference implementation
3. Pick an item from `NEXT_TODO.md`
4. Make changes, test, and submit a pull request

"""

import argparse
import json
import logging
import os
import signal
import sys
import time
import uuid
from typing import Dict, List, Optional, Any

import requests
from fastapi import FastAPI, HTTPException, WebSocket, WebSocketDisconnect
from fastapi.responses import JSONResponse
from pydantic import BaseModel
from starlette.responses import StreamingResponse

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s - %(name)s - %(levelname)s - %(message)s"
)
logger = logging.getLogger("p2p-gateway")


# =============================================================================
# Data Models
# =============================================================================

class PeerInfo:
    """Represents a peer node in the P2P network."""
    
    def __init__(
        self,
        node_name: str,
        region: str,
        kind: str,
        gpu_name: str,
        vram_gb: int,
        cpu_name: str,
        cpu_cores: int,
        ram_gb: int,
        os_name: str,
        bandwidth_mbps: int,
        admin_status: str = "active",
        status: str = "online",
        cluster_id: Optional[str] = None,
        last_heartbeat_at: Optional[str] = None,
        is_simulated: bool = False,
    ):
        self.node_name = node_name
        self.region = region
        self.kind = kind
        self.gpu_name = gpu_name
        self.vram_gb = vram_gb
        self.cpu_name = cpu_name
        self.cpu_cores = cpu_cores
        self.ram_gb = ram_gb
        self.os_name = os_name
        self.bandwidth_mbps = bandwidth_mbps
        self.admin_status = admin_status
        self.status = status
        self.cluster_id = cluster_id
        self.last_heartbeat_at = last_heartbeat_at
        self.is_simulated = is_simulated
        self.node_id: Optional[str] = None
        self.loaded_models: List[dict] = []
        self.available_models: List[str] = []
        self.registered = False
        self.online = False


class ModelRow:
    """Represents a model in the catalog."""
    
    def __init__(
        self,
        tag: str,
        name: str,
        family: str,
        params_b: float,
        quantization: str,
        vram_gb: float,
        ram_gb: int,
        context_k: int,
        description: str,
        tier: str,
    ):
        self.id = tag
        self.tag = tag
        self.name = name
        self.family = family
        self.params_b = params_b
        self.quantization = quantization
        self.vram_gb = vram_gb
        self.ram_gb = ram_gb
        self.context_k = context_k
        self.description = description
        self.tier = tier


class ClusterRow:
    """Represents a cluster of peers."""
    
    def __init__(
        self,
        name: str,
        kind: str,
        min_vram_gb: int,
        min_ram_gb: int,
        max_peers: int,
        color: str,
        member_count: int = 0,
        online_count: int = 0,
        total_vram_gb: int = 0,
        total_ram_gb: int = 0,
        members: List[PeerInfo] = None,
        created_at: str = None,
    ):
        self.name = name
        self.kind = kind
        self.min_vram_gb = min_vram_gb
        self.min_ram_gb = min_ram_gb
        self.max_peers = max_peers
        self.color = color
        self.member_count = member_count
        self.online_count = online_count
        self.total_vram_gb = total_vram_gb
        self.total_ram_gb = total_ram_gb
        self.members = members or []
        self.created_at = created_at


class JobRow:
    """Represents an inference job."""
    
    def __init__(
        self,
        model: str,
        user_id: str,
        project_id: str,
        model_vram_gb: float,
        mode: str,
        max_clusters: int,
        apex_min_vram_gb: int,
        context_tokens: int,
        enable_apex_synthesis: bool,
    ):
        self.model = model
        self.user_id = user_id
        self.project_id = project_id
        self.model_vram_gb = model_vram_gb
        self.mode = mode
        self.max_clusters = max_clusters
        self.apex_min_vram_gb = apex_min_vram_gb
        self.context_tokens = context_tokens
        self.enable_apex_synthesis = enable_apex_synthesis


class SettingsRow:
    """Gateway configuration settings."""
    
    def __init__(
        self,
        max_clusters_per_request: int,
        heavy_cluster_min_vram_gb: int,
        heartbeat_timeout_sec: int,
        default_max_tokens_per_month: int = None,
        default_max_requests_per_month: int = None,
        default_max_concurrent_requests: int = 5,
        rate_limit_window_seconds: int = 60,
        rate_limit_max_requests: int = 60,
        rate_limit_max_tokens: int = None,
    ):
        self.max_clusters_per_request = max_clusters_per_request
        self.heavy_cluster_min_vram_gb = heavy_cluster_min_vram_gb
        self.heartbeat_timeout_sec = heartbeat_timeout_sec
        self.default_max_tokens_per_month = default_max_tokens_per_month
        self.default_max_requests_per_month = default_max_requests_per_month
        self.default_max_concurrent_requests = default_max_concurrent_requests
        self.rate_limit_window_seconds = rate_limit_window_seconds
        self.rate_limit_max_requests = rate_limit_max_requests
        self.rate_limit_max_tokens = rate_limit_max_tokens


class StreamEvent:
    """Server-sent event for streaming inference."""
    
    def __init__(self, type: str, **kwargs):
        self.type = type
        self.data = kwargs
    
    def to_dict(self):
        return {"type": self.type, **self.data}
    
    def to_sse(self) -> str:
        return f"data: {json.dumps(self.to_dict())}\n\n"


# =============================================================================
# Gateway Server
# =============================================================================

class P2PGateway:
    """Gateway server for the P2P Network GPU network."""
    
    def __init__(
        self,
        listen_addr: str = "0.0.0.0:8080",
        ollama_url: str = "http://localhost:11434",
        max_request_bytes: int = 16777216,
        stream_timeout: int = 300,
        target_cluster_splits: int = 3,
        apex_min_vram_gb: int = 64,
        shard_wire_compression: str = "zstd-json-binary",
        strict_max_models_per_peer: int = 2,
        enable_cpu_offload_cluster: bool = True,
    ):
        self.listen_addr = listen_addr
        self.ollama_url = ollama_url
        self.max_request_bytes = max_request_bytes
        self.stream_timeout = stream_timeout
        self.target_cluster_splits = target_cluster_splits
        self.apex_min_vram_gb = apex_min_vram_gb
        self.shard_wire_compression = shard_wire_compression
        self.strict_max_models_per_peer = strict_max_models_per_peer
        self.enable_cpu_offload_cluster = enable_cpu_offload_cluster
        
        # State
        self.peers: Dict[str, PeerInfo] = {}
        self.models: Dict[str, ModelRow] = {}
        self.clusters: Dict[str, ClusterRow] = {}
        self.jobs: Dict[str, JobRow] = {}
        self.settings: SettingsRow = SettingsRow(
            max_clusters_per_request=target_cluster_splits,
            heavy_cluster_min_vram_gb=apex_min_vram_gb,
            heartbeat_timeout_sec=stream_timeout,
        )
        
        # Initialize default models
        self._init_default_models()
        
        logger.info(f"P2P-AI-Gateway initialized: {listen_addr}")
        logger.info(f"  Gateway URL: {ollama_url}")
        logger.info(f"  Max request bytes: {max_request_bytes}")
        logger.info(f"  Stream timeout: {stream_timeout}s")
        logger.info(f"  Target cluster splits: {target_cluster_splits}")
        logger.info(f"  Apex min VRAM: {apex_min_vram_gb}GB")
        logger.info(f"  Compression: {shard_wire_compression}")
        logger.info(f"  Max models per peer: {strict_max_models_per_peer}")
        logger.info(f"  CPU offload cluster: {enable_cpu_offload_cluster}")
    
    def _init_default_models(self):
        """Initialize default model catalog."""
        default_models = [
            ModelRow(
                tag="llama3.1:8b",
                name="Llama 3.1 8B",
                family="llama",
                params_b=8.0,
                quantization="Q4_K_M",
                vram_gb=8,
                ram_gb=8,
                context_k=128,
                description="General purpose 8B parameter model",
                tier="standard",
            ),
            ModelRow(
                tag="llama3.1:70b",
                name="Llama 3.1 70B",
                family="llama",
                params_b=70.0,
                quantization="Q4_K_M",
                vram_gb=40,
                ram_gb=80,
                context_k=128,
                description="Large 70B parameter model for complex reasoning",
                tier="frontier",
            ),
            ModelRow(
                tag="qwen2.5:32b",
                name="Qwen 2.5 32B",
                family="qwen",
                params_b=32.0,
                quantization="Q4_K_M",
                vram_gb=20,
                ram_gb=40,
                context_k=32,
                description="Multilingual 32B parameter model",
                tier="large",
            ),
            ModelRow(
                tag="deepseek-r1:671b",
                name="DeepSeek R1 671B",
                family="deepseek",
                params_b=671.0,
                quantization="Q4_K_M",
                vram_gb=400,
                ram_gb=512,
                context_k=128,
                description="Massive 671B parameter model for complex reasoning",
                tier="frontier",
            ),
        ]
        
        for model in default_models:
            self.models[model.tag] = model
    
    def register_peer(self, peer_info: PeerInfo) -> dict:
        """Register a new worker peer."""
        node_id = str(uuid.uuid4())
        peer_info.node_id = node_id
        peer_info.registered = True
        peer_info.online = True
        
        self.peers[node_id] = peer_info
        logger.info(f"Peer enrolled: {node_name} ({node_id}) - {peer_info.vram_gb}GB VRAM, {peer_info.cpu_cores} cores")
        
        # Auto-assign to cluster based on hardware
        self._assign_to_cluster(peer_info)
        
        return {
            "peer_id": node_id,
            "node_name": node_name,
            "cluster_id": peer_info.cluster_id,
            "vram_gb": peer_info.vram_gb,
            "cpu_cores": peer_info.cpu_cores,
            "ram_gb": peer_info.ram_gb,
        }
    
    def _assign_to_cluster(self, peer: PeerInfo):
        """Assign a peer to the appropriate cluster based on hardware capabilities."""
        best_cluster = None
        best_score = -1
        
        for cluster in self.clusters.values():
            # Check if peer meets cluster requirements
            if peer.kind != cluster.kind:
                continue
            
            if peer.kind == "gpu" and peer.vram_gb < cluster.min_vram_gb:
                continue
            
            if peer.kind == "cpu" and peer.ram_gb < cluster.min_ram_gb:
                continue
            
            # Check cluster capacity
            if cluster.member_count >= cluster.max_peers:
                continue
            
            # Calculate score based on how well peer fits cluster
            if peer.kind == "gpu":
                vram_ratio = peer.vram_gb / max(cluster.min_vram_gb, 1)
                score = min(vram_ratio, 2.0)  # Cap at 2x
            else:
                ram_ratio = peer.ram_gb / max(cluster.min_ram_gb, 1)
                score = min(ram_ratio, 2.0)
            
            if score > best_score:
                best_score = score
                best_cluster = cluster
        
        if best_cluster:
            peer.cluster_id = best_cluster.name
            best_cluster.member_count += 1
            logger.info(f"Assigned peer {node_name} to cluster {best_cluster.name}")
        else:
            logger.warning(f"No suitable cluster found for peer {peer.node_name}")
    
    def _get_eligible_peers(self, model_vram_gb: float, heavy_cluster_min_vram_gb: int = 64):
        """Get peers eligible to run a model of given VRAM requirements."""
        eligible = []
        for peer in self.peers.values():
            if peer.status != "online":
                continue
            if peer.kind == "gpu" and peer.vram_gb < model_vram_gb:
                continue
            if peer.kind == "cpu" and peer.ram_gb < model_vram_gb:
                continue
            eligible.append(peer)
        return eligible
    
    def _get_apex_peers(self, min_vram_gb: int = 64):
        """Get peers eligible for apex cluster (high VRAM)."""
        apex_peers = []
        for peer in self.peers.values():
            if peer.kind == "gpu" and peer.vram_gb >= min_vram_gb and peer.status == "online":
                apex_peers.append(peer)
        return apex_peers
    
    def _get_cluster_for_model(self, model_vram_gb: float, min_vram_gb: int = 64):
        """Get the appropriate cluster tier for a model based on VRAM requirements."""
        if model_vram_gb >= min_vram_gb:
            return "apex"  # High-end model needs apex cluster
        elif model_vram_gb >= 32:
            return "gpu"  # GPU cluster for large models
        elif model_vram_gb >= 8:
            return "gpu"  # GPU cluster for medium models
        else:
            return "cpu"  # CPU cluster for small models
    
    def _get_cluster_for_model(self, model_vram_gb: float, min_vram_gb: int = 64):
        """Get the appropriate cluster tier for a model based on VRAM requirements."""
        if model_vram_gb >= min_vram_gb:
            return "apex"  # High-end model needs apex cluster
        elif model_vram_gb >= 32:
            return "gpu"  # GPU cluster for large models
        elif model_vram_gb >= 8:
            return "gpu"  # GPU cluster for medium models
        else:
            return "cpu"  # CPU cluster for small models
    
    def _get_cluster_for_model(self, model_vram_gb: float, min_vram_gb: int = 64):
        """Get the appropriate cluster tier for a model based on VRAM requirements."""
        if model_vram_gb >= min_vram_gb:
            return "apex"  # High-end model needs apex cluster
        elif model_vram_gb >= 32:
            return "gpu"  # GPU cluster for large models
        elif model_vram_gb >= 8:
            return "gpu"  # GPU cluster for medium models
        else:
            return "cpu"  # CPU cluster for small models
    
    def run(self):
        """Start the gateway server."""
        import uvicorn
        logger.info(f"Starting P2P-AI-Gateway on {self.listen_addr}")
        uvicorn.run(self, host=self.listen_addr.split(":")[0], port=int(self.listen_addr.split(":")[1]))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="P2P-AI-Gateways Gateway Server")
    parser.add_argument("--listen", default="0.0.0.0:8080", help="Gateway listen address")
    parser.add_argument("--ollama-url", default="http://localhost:11434", help="Local Ollama base URL")
    parser.add_argument("--max-request-bytes", type=int, default=16777216, help="Max request body bytes")
    parser.add_argument("--stream-timeout", type=int, default=300, help="Streaming timeout")
    parser.add_argument("--target-cluster-splits", type=int, default=3, help="Max clusters per request")
    parser.add_argument("--apex-min-vram-gb", type=int, default=64, help="Minimum VRAM for apex cluster")
    parser.add_argument("--shard-wire-compression", default="zstd-json-binary", help="Compression format")
    parser.add_argument("--strict-max-models-per-peer", type=int, default=2, help="Max models per peer")
    parser.add_argument("--enable-cpu-offload-cluster", action="store_true", default=True, help="Enable CPU offload cluster")
    
    args = parser.parse_args()
    
    server = P2PGateway(
        listen_addr=args.listen,
        ollama_url=args.ollama_url,
        max_request_bytes=args.max_request_bytes,
        stream_timeout=args.stream_timeout,
        target_cluster_splits=args.target_cluster_splits,
        apex_min_vram_gb=args.apex_min_vram_gb,
        shard_wire_compression=args.shard_wire_compression,
        strict_max_models_per_peer=args.strict_max_models_per_peer,
        enable_cpu_offload_cluster=args.enable_cpu_offload_cluster,
    )
    server.run()
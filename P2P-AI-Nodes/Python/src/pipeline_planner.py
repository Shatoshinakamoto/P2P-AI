"""
Pipeline Planner - Capacity- and latency-aware layer partitioning.

Determines how model layers should be partitioned across pipeline stages
based on device capabilities, latency constraints, and workload balancing.
"""

import logging
import math
from typing import List, Dict, Any, Optional
from dataclasses import dataclass

logger = logging.getLogger("p2pgpu.pipeline_planner")


@dataclass
class DeviceCapability:
    """Describes a device's capabilities for pipeline planning."""
    peer_id: str
    device_index: int
    vram_gb: int
    ram_gb: int
    cpu_cores: int
    compute_capability: str  # e.g., "cuda", "cpu", "metal"
    latency_ms: float  # Estimated latency to this device
    throughput_tps: float  # Estimated throughput in tokens/sec


@dataclass
class StageAssignment:
    """Represents a pipeline stage assignment."""
    stage_index: int
    peer_id: str
    device_index: int
    layer_begin: int  # inclusive
    layer_end: int      # exclusive
    estimated_vram_bytes: int
    is_apex_synthesis: bool = False


class PipelinePlanner:
    """
    Partitions model layers across multiple devices/peers for pipeline parallelism.
    
    Uses capacity- and latency-aware partitioning to ensure each stage fits
    on its assigned device while minimizing communication overhead.
    """
    
    def __init__(self, max_link_latency_us: int = 2000, reserve_permille: int = 50):
        self.max_link_latency_us = max_link_latency_us
        self.reserve_permille = reserve_permille  # Safety reserve in permille (0-1000)
    
    def plan_pipeline(self, layer_count: int, devices: List[DeviceCapability],
                     weight_bytes_per_layer: int, kv_bytes_per_layer: int,
                     runtime_overhead_bytes: int,
                     enable_apex: bool = False,
                     apex_min_vram_gb: int = 64) -> List[StageAssignment]:
        """
        Plan a pipeline partition across devices.
        
        Args:
            layer_count: Total number of model layers
            devices: List of available devices ordered by pipeline order
            weight_bytes_per_layer: Weight bytes per model layer
            kv_bytes_per_layer: KV cache bytes per layer
            runtime_overhead_bytes: Runtime overhead per device
            enable_apex: Whether to use apex cluster for final synthesis
            apex_min_vram_gb: Minimum VRAM for apex cluster peers
            
        Returns:
            List of StageAssignment objects
        """
        if not devices:
            logger.error("No devices provided for planning")
            return []
        
        if layer_count == 0:
            logger.error("Layer count must be greater than 0")
            return []
        
        # Calculate usable capacity per device
        device_capacities = []
        for device in devices:
            usable_vram = device.vram_gb * (1024 ** 3) * (1 - self.reserve_permille / 1000)
            usable_vram = max(0, usable_vram - runtime_overhead_bytes)
            usable_kv = max(0, device.free_ram_bytes if hasattr(device, 'free_ram_bytes') else device.ram_gb * (1024 ** 3) - runtime_overhead_bytes)
            
            max_layers_by_vram = usable_vram // max(weight_bytes_per_layer, 1)
            max_layers_by_kv = usable_kv // max(kv_bytes_per_layer, 1)
            max_layers = min(max_layers_by_vram, max_layers_by_kv, layer_count)
            
            device_capacities.append({
                'device': device,
                'max_layers': max_layers,
                'usable_vram': usable_vram,
            })
        
        # Sort devices by capacity for greedy assignment
        devices.sort(key=lambda d: d.max_layers, reverse=True)
        
        # Assign layers greedily
        assignments = []
        remaining_layers = layer_count
        layer_begin = 0
        
        for i, device in enumerate(devices):
            if remaining_layers <= 0:
                break
                
            # Calculate layers for this device based on capacity
            device_max_layers = min(device.max_layers, remaining_layers)
            layer_end = min(layer_begin + device_max_layers, layer_count)
            
            is_apex = (device.device_index == len(devices) - 1 and 
                      enable_apex and device.vram_gb >= apex_min_vram_gb)
            
            assignment = StageAssignment(
                stage_index=len(assignments),
                peer_id=device.peer_id,
                device_index=device.device_index,
                layer_begin=layer_begin,
                layer_end=layer_end,
                estimated_vram_bytes=device_max_layers * weight_bytes_per_layer,
                is_apex_synthesis=is_apex,
            )
            
            assignments.append(assignment)
            layer_begin = layer_end
            
            if layer_begin >= layer_count:
                break
        
        # If we have remaining layers and an apex cluster, assign remaining to apex
        if layer_begin < layer_count and enable_apex:
            apex_devices = [d for d in devices if d.device_index == len(devices) - 1 and d.vram_gb >= apex_min_vram_gb]
            if apex_devices:
                apex_device = apex_devices[0]
                remaining = layer_count - layer_begin
                assignment = StageAssignment(
                    stage_index=len(assignments),
                    peer_id=apex_device.peer_id,
                    device_index=apex_device.device_index,
                    layer_begin=layer_begin,
                    layer_end=layer_count,
                    estimated_vram_bytes=remaining * weight_bytes_per_layer,
                    is_apex_synthesis=True,
                )
                assignments.append(assignment)
        
        return assignments


# Legacy function for backward compatibility
def plan_pipeline(layer_count: int, weight_bytes_per_layer: int,
                  kv_bytes_per_layer: int, runtime_overhead_bytes: int,
                  devices: List[Dict[str, Any]],
                  apex_min_vram_gb: int = 64,
                  enable_apex: bool = True) -> List[Dict[str, Any]]:
    """
    Legacy function for pipeline planning.
    
    Args:
        layer_count: Total number of model layers
        weight_bytes_per_layer: Weight bytes per layer
        kv_bytes_per_layer: KV bytes per layer
        runtime_overhead_bytes: Runtime overhead per device
        devices: List of device dicts with peer_id, device_index, vram_gb, etc.
        apex_min_vram_gb: Minimum VRAM for apex cluster
        enable_apex: Whether to use apex cluster
        
    Returns:
        List of stage assignment dicts
    """
    # Convert dict devices to DeviceCapability objects
    device_objs = []
    for d in devices:
        device_objs.append(DeviceCapability(
            peer_id=d.get('peer_id', 'unknown'),
            device_index=d.get('device_index', 0),
            vram_gb=d.get('vram_gb', 0),
            ram_gb=d.get('ram_gb', 0),
            cpu_cores=d.get('cpu_cores', 0),
        ))
    
    planner = PipelinePlanner()
    plan = planner.plan_pipeline(
        layer_count=layer_count,
        devices=device_objs,
        weight_bytes_per_layer=weight_bytes_per_layer,
        kv_bytes_per_layer=kv_bytes_per_layer,
        runtime_overhead_bytes=runtime_overhead_bytes,
        enable_apex=enable_apex,
        apex_min_vram_gb=apex_min_vram_gb,
    )
    
    return [
        {
            'stage_index': s.stage_index,
            'peer_id': s.peer_id,
            'device_index': s.device_index,
            'layer_begin': s.layer_begin,
            'layer_end': s.layer_end,
            'estimated_vram_bytes': s.estimated_vram_bytes,
            'is_apex_synthesis': s.is_apex_synthesis,
        }
        for s in plan
    ]
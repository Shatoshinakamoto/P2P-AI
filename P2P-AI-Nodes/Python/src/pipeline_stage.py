"""
Pipeline Stage Execution - StageRunner for Python Worker

Handles the execution of model layers assigned to this worker.
Supports GPU/CPU inference with various backends (llama.cpp/GGML, ONNX, etc.)
"""

import logging
import time
from typing import Dict, List, Optional, Any
from dataclasses import dataclass

logger = logging.getLogger("p2pgpu.stage_runner")


class StageRunner:
    """
    Executes a pipeline stage - responsible for running model layers
    assigned to this worker peer.
    
    Similar to C++ StageRunner but implemented in Python for flexibility.
    Can use llama.cpp/GGML, ONNX, or other backends for inference.
    """
    
    def __init__(self, session_id: str, session_timeout: int = 300):
        self.session_id = session_id
        self.session_timeout = session_timeout
        
        # Stage state
        self.session_state = "created"
        self.backend = None
        self.stage_begin = 0
        self.stage_end = 0
        self.loaded = False
        self.stage_tensors = []
        
        # Performance tracking
        self.last_heartbeat = time.time()
        self.total_inferences = 0
        self.total_tokens = 0
        self.total_duration_ms = 0
        
    def prepare(self, layer_begin: int, layer_end: int, 
                model_path: str = None, model_digest: str = None) -> bool:
        """Prepare the stage by loading model layers."""
        if self.loaded:
            logger.warning("Stage already loaded, reloading...")
            self.release()
        
        self.stage_begin = layer_begin
        self.stage_end = layer_end
        self.session_state = "loading"
        
        try:
            # Load model layers for this stage
            self.backend = ModelLoader(
                model_path=model_path,
                model_digest=model_digest,
                layer_begin=layer_begin,
                layer_end=layer_end,
            )
            
            if not self.backend.load_stage():
                logger.error(f"Failed to load stage layers {layer_begin}-{layer_end}")
                self.session_state = "failed"
                return False
            
            self.loaded = True
            self.session_state = "ready"
            logger.info(f"Stage {layer_begin}-{layer_end} loaded successfully")
            return True
            
        except Exception as e:
            logger.error(f"Failed to prepare stage: {e}")
            self.session_state = "failed"
            return False
    
    def execute(self, input_tensor: Any) -> Optional[Any]:
        """Execute the pipeline stage on input tensor."""
        if not self.loaded:
            logger.error("Stage not loaded")
            return None
        
        if self.session_state != "ready":
            logger.error(f"Stage not ready: {self.session_state}")
            return None
        
        start_time = time.time()
        
        try:
            # Execute the stage - forward pass through model layers
            output = self.backend.forward(input_tensor)
            
            duration_ms = int((time.time() - start_time) * 1000)
            
            return output
            
        except Exception as e:
            logger.error(f"Stage execution failed: {e}")
            return None
    
    def release(self):
        """Release the stage and free resources."""
        if self.backend:
            self.backend.release()
        self.loaded = False
        self.session_state = "unloaded"
        logger.info(f"Stage {self.stage_begin}-{self.stage_end} unloaded")
    
    def get_stats(self) -> dict:
        """Get stage statistics."""
        return {
            "session_id": self.session_id,
            "stage_begin": self.stage_begin,
            "stage_end": self.stage_end,
            "loaded": self.loaded,
            "state": self.session_state,
            "total_inferences": self.total_inferences,
            "total_tokens": self.total_tokens,
            "total_duration_ms": self.total_duration_ms,
        }
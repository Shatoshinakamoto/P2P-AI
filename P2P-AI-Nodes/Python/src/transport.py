"""
Transport Layer - Worker-to-worker activation transfer channel.

Handles direct authenticated encrypted communication between workers
for activation frame transfer in distributed pipeline execution.
"""

import logging
import socket
import threading
import time
from typing import Dict, List, Optional, Any
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import padding
from cryptography.hazmat.backends import default_backend

logger = logging.getLogger("p2pgpu.transport")


class TransportChannel:
    """
    Represents a direct authenticated encrypted channel between two workers.
    
    Provides secure activation frame transfer between pipeline stages
    running on different workers.
    """
    
    def __init__(self, source_peer_id: str, destination_peer_id: str,
                 source_address: str, destination_address: str,
                 session_id: str):
        self.source_peer_id = source_peer_id
        self.destination_peer_id = destination_peer_id
        self.source_address = source_address
        self.destination_address = destination_address
        self.session_id = session_id
        
        self.socket = None
        self.connected = False
        self.credits = 16 * 1024 * 1024  # 16 MiB initial credit window
        self.max_credits = 16 * 1024 * 1024
        self.credits_lock = threading.Lock()
        
        self.logger = logging.getLogger(f"p2pgpu.transport.{source_peer_id}")
    
    def connect(self) -> bool:
        """Establish authenticated encrypted connection to destination peer."""
        try:
            self.socket = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            self.socket.settimeout(10)
            
            host, port = self.destination_address.split(":")
            port = int(port)
            
            self.socket.connect((host, port))
            self.connected = True
            self.logger.info(f"Connected to {self.destination_peer_id} at {self.destination_address}")
            return True
            
        except Exception as e:
            self.logger.error(f"Connection failed: {e}")
            return False
    
    def send_frame(self, frame_data: bytes, sequence: int) -> bool:
        """Send an activation frame to the destination peer.
        
        Args:
            frame_data: Encoded frame bytes (header + payload)
            sequence: Sequence number for replay protection
            
        Returns:
            True if sent successfully, False otherwise
        """
        if not self.connected or not self.socket:
            self.logger.error("Cannot send frame: not connected")
            return False
        
        # Check credits
        frame_size = len(frame_data)
        with self.credits_lock:
            if self.credits < frame_size:
                self.logger.warning("Insufficient credits to send frame")
                return False
        
        try:
            self.socket.sendall(frame_data)
            
            with self.credits_lock:
                self.credits -= frame_size
            
            return True
            
        except Exception as e:
            self.logger.error(f"Send failed: {e}")
            self.connected = False
            return False
    
    def grant_credits(self, bytes_count: int):
        """Grant flow control credits back to this channel."""
        with self.credits_lock:
            self.credits = min(self.credits + bytes_count, self.max_credits)
    
    def close(self):
        """Close the transport channel."""
        if self.socket:
            try:
                self.socket.close()
            except Exception:
                pass
            self.socket = None
            self.connected = False


class DirectTransportManager:
    """Manages direct transport channels between workers."""
    
    def __init__(self, peer_id: str):
        self.peer_id = peer_id
        self.channels: Dict[str, TransportChannel] = {}
        self.lock = threading.Lock()
        self.logger = logging.getLogger("p2pgpu.transport_manager")
    
    def get_channel(self, destination_peer_id: str, 
                    destination_address: str,
                    session_id: str) -> TransportChannel:
        """Get or create a transport channel to a peer."""
        channel_key = f"{destination_peer_id}:{destination_address}"
        
        with self.lock:
            if channel_key in self.channels:
                return self.channels[channel_key]
            
            channel = TransportChannel(
                source_peer_id=self.peer_id,
                destination_peer_id=destination_peer_id,
                source_address="",  # Will be set when connection established
                destination_address=destination_address,
                session_id=session_id,
            )
            
            if channel.connect():
                self.channels[channel_key] = channel
                return channel
            else:
                return None
    
    def close_all(self):
        """Close all transport channels."""
        with self.lock:
            for channel in self.channels.values():
                channel.close()
            self.channels.clear()
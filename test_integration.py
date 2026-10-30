#!/usr/bin/env python3
"""
P2P Network GPU - Integration Test Suite

Tests the complete distributed inference pipeline:
1. Health checks for all services
2. User authentication (login/register)
3. Model catalog and availability
4. Peer enrollment and management
5. Cluster management
6. Distributed inference (chat)
7. Usage tracking and rate limiting
8. Project management
9. Admin operations

Run with: python3 test_integration.py

Prerequisites:
- All services running (docker compose up)
- Python 3.7+
"""

import json
import os
import sys
import time
from typing import Dict, Any, Optional
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

# Configuration
BASE_URL = os.getenv("P2P_WEB_URL", "http://localhost:3000").rstrip("/")
API_BASE = f"{BASE_URL}/api"
GATEWAY_BASE_URL = os.getenv("P2P_GATEWAY_URL", "http://localhost:8080").rstrip("/")
TEST_USER_EMAIL = f"test_user_{int(time.time())}@example.com"
TEST_USER_NAME = "Test User"
TEST_USER_PASSWORD = "test_password123"
ADMIN_EMAIL = "admin@p2p-network-gpu.local"
ADMIN_PASSWORD = "admin_password"

# Test results
passed = 0
failed = 0
errors = []


def log_test(name: str, success: bool, message: str = ""):
    global passed, failed
    if success:
        print(f"  ✓ {name}")
        passed += 1
    else:
        print(f"  ✗ {name}: {message}")
        failed += 1
        errors.append(f"{name}: {message}")


def request_json(url: str, method: str = "GET", data: Any = None,
                 headers: Optional[Dict[str, str]] = None) -> tuple:
    """Make a bounded-timeout JSON request and decode its status and body."""
    request_headers = dict(headers or {})
    body = None
    if data is not None:
        body = json.dumps(data).encode("utf-8")
        request_headers.setdefault("Content-Type", "application/json")
    request = Request(url, data=body, headers=request_headers, method=method)
    try:
        with urlopen(request, timeout=10) as response:
            status, response_body = response.status, response.read()
    except HTTPError as error:
        status, response_body = error.code, error.read()
    except (URLError, TimeoutError, OSError) as error:
        return 0, {"error": str(error)}
    try:
        return status, json.loads(response_body.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError):
        return status, {"text": response_body.decode("utf-8", errors="replace")}


def make_request(method: str, endpoint: str, data: Any = None,
                 headers: Optional[Dict[str, str]] = None) -> tuple:
    """Make an API request and return (status_code, response_data)."""
    return request_json(f"{API_BASE}{endpoint}", method, data, headers)


def test_health_checks():
    """Test that all services are healthy."""
    print("\n=== Health Checks ===")
    
    try:
        gateway_status, data = request_json(f"{GATEWAY_BASE_URL}/api/tags")
    except (URLError, TimeoutError, OSError) as exc:
        gateway_status, data = 0, {"error": str(exc)}
    log_test("Gateway Ollama-compatible tags", gateway_status == 200,
             f"Got status {gateway_status}" if gateway_status else data["error"])
    
    # Test models endpoint
    status, data = make_request("GET", "/models")
    log_test("Models endpoint", status == 200, f"Got status {status}")


def test_user_authentication():
    """Test user registration and login."""
    print("\n=== User Authentication ===")
    
    # Test registration
    status, data = make_request("POST", "/auth?action=register", {
        "email": TEST_USER_EMAIL,
        "name": TEST_USER_NAME,
        "role": "user"
    })
    log_test("User registration", status == 200, f"Got status {status}, data: {data}")
    
    # Test login
    status, data = make_request("POST", "/auth?action=login", {
        "email": TEST_USER_EMAIL,
        "name": TEST_USER_NAME,
        "role": "user"
    })
    log_test("User login", status == 200, f"Got status {status}, data: {data}")
    
    # Store auth token for later tests
    global auth_token
    if status == 200 and "token" in data:
        auth_token = data["token"]
    else:
        auth_token = None


def test_model_catalog():
    """Test model catalog endpoints."""
    print("\n=== Model Catalog ===")
    
    status, data = make_request("GET", "/models")
    log_test("Get models", status == 200, f"Got status {status}")
    
    if status == 200 and "models" in data:
        models = data["models"]
        log_test("Models list not empty", len(models) > 0, f"Got {len(models)} models")
        
        if len(models) > 0:
            model = models[0]
            log_test("Model has required fields", 
                     all(k in model for k in ["tag", "name", "vramGb", "tier"]),
                     f"Model keys: {list(model.keys())}")


def test_peer_management():
    """Test peer enrollment and management."""
    print("\n=== Peer Management ===")
    
    # Test listing peers
    status, data = make_request("GET", "/peers")
    log_test("List peers", status == 200, f"Got status {status}")
    
    # Test enrolling a new peer
    status, data = make_request("POST", "/peers", {
        "name": "test-gpu-node",
        "region": "us-east",
        "kind": "gpu",
        "gpuName": "NVIDIA RTX 4090 24GB",
        "vramGb": 24,
        "cpuName": "AMD Ryzen 9 7950X",
        "cpuCores": 16,
        "ramGb": 64,
        "os": "ubuntu-24.04",
        "bandwidthMbps": 1000
    })
    log_test("Enroll peer", status in (200, 201), f"Got status {status}, data: {data}")


def test_cluster_management():
    """Test cluster management."""
    print("\n=== Cluster Management ===")
    
    # Test listing clusters
    status, data = make_request("GET", "/clusters")
    log_test("List clusters", status == 200, f"Got status {status}")
    
    # Test creating a cluster
    status, data = make_request("POST", "/clusters", {
        "name": "Test GPU Cluster",
        "description": "Test cluster for integration tests",
        "kind": "gpu",
        "minVramGb": 24,
        "minRamGb": 64,
        "maxPeers": 10,
        "color": "indigo"
    })
    log_test("Create cluster", status in (200, 201), f"Got status {status}, data: {data}")


def test_distributed_inference():
    """Test distributed inference via chat endpoint."""
    print("\n=== Distributed Inference ===")
    
    # First, get available models
    status, data = make_request("GET", "/models")
    if status != 200 or "models" not in data or len(data["models"]) == 0:
        log_test("Distributed inference", False, "No models available")
        return
    
    model = data["models"][0]["tag"]
    
    # Test chat inference
    status, data = make_request("POST", "/chat", {
        "model": model,
        "prompt": "Explain distributed GPU inference in 3 bullet points.",
        "stream": False,
        "mode": "replica",
        "max_clusters": 3,
        "heavy_cluster_min_vram_gb": 64,
        "enable_apex_synthesis": True
    })
    
    log_test("Chat inference", status == 200, f"Got status {status}, data keys: {list(data.keys()) if isinstance(data, dict) else 'not dict'}")
    
    if status == 200 and "stats" in data:
        stats = data["stats"]
        log_test("Inference stats present", "tokens" in stats, f"Stats: {stats}")
        log_test("Inference has clusters", "clusters" in stats, f"Stats keys: {list(stats.keys())}")
        log_test("Inference has compression stats", "rawKb" in stats and "compressedKb" in stats, f"Stats keys: {list(stats.keys())}")


def test_usage_tracking():
    """Test usage tracking endpoints."""
    print("\n=== Usage Tracking ===")
    
    # Test getting usage stats
    status, data = make_request("GET", "/usage?userId=test_user")
    log_test("Get usage stats", status in (200, 404), f"Got status {status}")


def test_rate_limiting():
    """Test rate limiting."""
    print("\n=== Rate Limiting ===")
    
    status, data = make_request("POST", "/rate-limit", {
        "userId": "test_user",
        "tokens": 100
    })
    log_test("Rate limit check", status == 200, f"Got status {status}, data: {data}")


def test_project_management():
    """Test project management."""
    print("\n=== Project Management ===")
    
    # Test creating a project
    status, data = make_request("POST", "/projects", {
        "name": "Test Project",
        "description": "Test project for integration tests",
        "ownerId": "test_user",
        "isPublic": False,
        "maxTokensPerMonth": 100000,
        "maxRequestsPerMonth": 10000,
        "maxConcurrentRequests": 5,
        "allowedModels": ["llama3.1:8b", "qwen2.5:32b"]
    })
    log_test("Create project", status in (200, 201), f"Got status {status}, data: {data}")
    
    # Test listing projects
    status, data = make_request("GET", "/projects?userId=test_user")
    log_test("List user projects", status == 200, f"Got status {status}")


def test_supply_compute():
    """Test supply compute endpoint."""
    print("\n=== Supply Compute ===")
    
    # Test getting supply info
    status, data = make_request("GET", "/supply?userId=test_user")
    log_test("Get supply info", status == 200, f"Got status {status}, data: {data}")
    
    # Test enrolling as a supplier
    status, data = make_request("POST", "/supply", {
        "userId": "test_user",
        "nodeName": "test-gpu-rig",
        "region": "us-east",
        "kind": "gpu",
        "gpuName": "NVIDIA RTX 4090 24GB",
        "vramGb": 24,
        "cpuName": "AMD Ryzen 9 7950X",
        "cpuCores": 16,
        "ramGb": 64,
        "os": "ubuntu-24.04",
        "bandwidthMbps": 1000
    })
    log_test("Enroll as supplier", status in (200, 201), f"Got status {status}, data: {data}")


def test_admin_endpoints():
    """Test admin endpoints (will fail for regular user, that's expected)."""
    print("\n=== Admin Endpoints ===")
    
    # Test admin dashboard (should fail for regular user)
    status, data = make_request("GET", "/admin?userId=test_user")
    log_test("Admin access denied for regular user", status in (403, 401), f"Got status {status}")


def run_all_tests():
    """Run all integration tests."""
    print("=" * 60)
    print("P2P Network GPU - Integration Test Suite")
    print("=" * 60)
    print(f"Base URL: {API_BASE}")
    print(f"Test User: {TEST_USER_EMAIL}")
    print("=" * 60)
    
    test_health_checks()
    test_user_authentication()
    test_model_catalog()
    test_peer_management()
    test_cluster_management()
    test_distributed_inference()
    test_usage_tracking()
    test_rate_limiting()
    test_project_management()
    test_supply_compute()
    test_admin_endpoints()
    
    # Summary
    print("\n" + "=" * 60)
    print(f"Results: {passed} passed, {failed} failed out of {passed + failed} total")
    if failed > 0:
        print("\nFailed tests:")
        for error in errors:
            print(f"  - {error}")
    print("=" * 60)
    
    return failed == 0


if __name__ == "__main__":
    success = run_all_tests()
    sys.exit(0 if success else 1)

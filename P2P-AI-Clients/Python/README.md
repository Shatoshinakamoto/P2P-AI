# P2P AI Python client (`p2pai`)

The Python client of a P2P AI gateway, standard library only, Python 3.9+
([docs/features/client-sdk-python.md](../../docs/features/client-sdk-python.md)).

```sh
python3 -m unittest discover -s tests     # unit tests against loopback test gateways (TLS ones need openssl)
python3 -m pip install .                  # optional; no dependencies
```

```python
from p2pai import Client
c = Client("https://gateway.example:8080", key, ca_file="gateway-ca.pem")
for chunk in c.chat_stream("qwen2.5:7b", [{"role": "user", "content": "hi"}]):
    print(chunk["choices"][0]["delta"].get("content", ""), end="")
```

End-to-end against a real gateway and node over TLS: `python3 scripts/client_sdk_e2e.py --client python` from the
repository root. `tests/e2e_driver.py` is the driver it runs; unit test discovery skips it.

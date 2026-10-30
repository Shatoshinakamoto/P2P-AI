"""Entry point: python -m p2p_gateway  (configuration via GATEWAY_* env vars)."""
import logging
import sys

from .config import Config, ConfigError
from .server import serve


def main() -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
    try:
        cfg = Config.from_env()
    except ConfigError as e:
        print(f"configuration error: {e}", file=sys.stderr)
        return 2
    logging.getLogger("p2p-gateway").info("listening on %s (tiers=%s)", cfg.listen, [c[0] for c in cfg.clusters])
    serve(cfg)
    return 0


if __name__ == "__main__":
    sys.exit(main())

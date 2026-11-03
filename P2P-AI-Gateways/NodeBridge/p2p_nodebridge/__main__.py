"""python -m p2p_nodebridge  (configuration via BRIDGE_* env vars; see ../README.md)."""
import logging
import sys

from aiohttp import web

from .bridge import Bridge, Config, ConfigError, Identity


def main() -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
    try:
        cfg = Config.from_env()
    except (ConfigError, ValueError) as e:
        print(f"configuration error: {e}", file=sys.stderr)
        return 2
    ident = Identity.load_or_create(cfg.key_file)
    logging.getLogger("p2p-nodebridge").info("gateway_id=%s gateway_public_key_hex=%s", cfg.gateway_id, ident.public.hex())
    host, _, port = cfg.listen.rpartition(":")
    web.run_app(Bridge(cfg, ident).app(), host=host, port=int(port), print=None)
    return 0


if __name__ == "__main__":
    sys.exit(main())

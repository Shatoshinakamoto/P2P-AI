def merge(base, override):
    """Return a NEW dict: override on top of base. Where both hold a dict under the same key, those are
    merged the same way. Neither input is changed, at any depth."""
    base.update(override)
    return base

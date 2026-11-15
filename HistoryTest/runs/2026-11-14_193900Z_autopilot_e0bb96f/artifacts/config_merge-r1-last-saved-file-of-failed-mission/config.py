def merge(base, override):
    """Return a NEW dict: override on top of base. Where both hold a dict under the same key,
    those are merged the same way. Neither input is changed, at any depth."""
    if not override:
        return base.copy()

    result = base.copy()
    for key, value in override.items():
        if isinstance(value, dict) and key in result and isinstance(result[key], dict):
            result[key] = merge(result[key], value)
        else:
            result[key] = value
    return result


def merge(base, updates):
    result = base.copy()
    for key, value in updates.items():
        if isinstance(value, dict) and key in result and isinstance(result[key], dict):
            result[key] = merge(result[key], value)
        else:
            result[key] = value
    return result

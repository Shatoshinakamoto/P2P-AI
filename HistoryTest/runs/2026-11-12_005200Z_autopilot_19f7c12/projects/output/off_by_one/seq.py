def last_n(items, n):
    """Return the last n items of a list (an empty list when n is 0)."""
    if n == 0:
        return []
    return items[-n:]


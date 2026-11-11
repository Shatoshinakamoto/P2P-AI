from util import clamp


def volume(level):
    """Volume between 0 and 10."""
    return clamp(level, 0, 10)

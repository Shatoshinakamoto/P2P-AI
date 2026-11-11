class LRU:
    """A cache of at most `capacity` keys. get returns None for a missing key. Both get and put make the key
    the most recently used; when a new key does not fit, the least recently used key is dropped."""

    def __init__(self, capacity):
        raise NotImplementedError

    def get(self, key):
        raise NotImplementedError

    def put(self, key, value):
        raise NotImplementedError

class LRU:
    """A cache of at most `capacity` keys. get returns None for a missing key. Both get and put make the key
    the most recently used; when a new key does not fit, the least recently used key is dropped."""

    def __init__(self, capacity):
        self.capacity = capacity
        self.cache = {}
        self.order = []

    def get(self, key):
        if key in self.cache:
            self.order.remove(key)
            self.order.append(key)
            return self.cache[key]
        return None

    def put(self, key, value):
        if key in self.cache:
            self.cache[key] = value
            self.order.remove(key)
            self.order.append(key)
        else:
            if len(self.cache) >= self.capacity:
                oldest_key = [REDACTED:secret]
                del self.cache[oldest_key]
            self.cache[key] = value
            self.order.append(key)



class LRU:
    """A cache of at most `capacity` keys. get returns None for a missing key. Both get and put make the key
    the most recently used; when a new key does not fit, the least recently used key is dropped."""

    def __init__(self, capacity):
        self.capacity = capacity
self.cache = {}
self.order = []

    def get(self, key):
        self.capacity = capacity
self.cache = {}
self.order = []

    def put(self, key, value):
        self.capacity = capacity
self.cache = {}
self.order = []

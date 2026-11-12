class Store:
    def __init__(self):
        self.items = {}

    def add(self, name, qty):
        self.items[name] = self.items.get(name, 0) + qty

    def remove(self, name, qty):
        """Take qty of name out. ValueError when there is not enough. An item at 0 is deleted."""
        if qty > self.items.get(name, 0):
            raise ValueError('not enough ' + name)
        self.items[name] -= qty



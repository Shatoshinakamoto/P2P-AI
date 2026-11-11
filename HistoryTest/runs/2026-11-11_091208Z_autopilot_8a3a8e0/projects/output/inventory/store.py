class Store:
    def __init__(self):
        self.items = {}

    def add(self, name, qty):
        self.items[name] = self.items.get(name, 0) + qty

    def remove(self, name, qty):
        if qty > self.items.get(name, 0):
            raise ValueError('not enough ' + name)
        self.items[name] -= qty
        if self.items[name] == 0:
            del self.items[name]

def report(store):
    return '\n'.join(name + ': ' + str(qty) for name, qty in sorted(store.items.items()))

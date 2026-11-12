def report(store):
    """One line per item, sorted by name: 'name: qty'. No trailing newline."""
    items = sorted(store.items.items(), key=lambda x: x[0])
    return '\n'.join(name + ': ' + str(qty) for name, qty in items if qty > 0)



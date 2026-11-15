def report(store):
    """One line per item, sorted by name: 'name: qty'. No trailing newline."""
    return '\n'.join(name + ': ' + str(qty) for name, qty in sorted(store.items.items()) if qty > 0)


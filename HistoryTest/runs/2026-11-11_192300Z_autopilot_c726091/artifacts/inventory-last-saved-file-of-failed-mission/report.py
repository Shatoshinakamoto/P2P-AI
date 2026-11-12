def report(stock): result = [] for product, quantity in stock.items(): if quantity > 0: result.append(f'{product}: {quantity}') result.sort() return '\n'.join(result)



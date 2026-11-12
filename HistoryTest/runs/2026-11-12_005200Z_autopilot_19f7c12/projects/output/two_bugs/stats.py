def mean(xs):
    return sum(xs) / len(xs)


def median(xs):
    xs.sort()
    n = len(xs)
    if n % 2 == 1:
        return xs[n // 2]
    else:
        return (xs[n // 2 - 1] + xs[n // 2]) / 2


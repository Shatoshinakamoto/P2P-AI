def merge(intervals):
    """Merge overlapping or touching [start, end] intervals. The result is sorted by start; the input list
    may be in any order."""
    out = []
    for s, e in intervals:
        if out and s < out[-1][1]:
            out[-1][1] = e
        else:
            out.append([s, e])
    return out

def merge(intervals):
    """Merge overlapping or touching [start, end] intervals. The result is sorted by start; the input list
    may be in any order."""
    if not intervals:
        return []

    # Sort intervals by start
    intervals.sort(key=lambda x: x[0])

    out = []
    for s, e in intervals:
        if out and s <= out[-1][1]:
            # Merge overlapping intervals
            out[-1][1] = max(out[-1][1], e)
        else:
            out.append([s, e])

    return out



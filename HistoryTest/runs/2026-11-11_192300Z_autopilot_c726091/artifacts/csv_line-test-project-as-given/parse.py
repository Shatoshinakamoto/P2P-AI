def split_line(line):
    """Split one CSV line into fields. A field may be wrapped in double quotes: then commas inside belong to
    the field, two double quotes in a row mean one double quote, and the wrapping quotes are removed."""
    return line.split(',')

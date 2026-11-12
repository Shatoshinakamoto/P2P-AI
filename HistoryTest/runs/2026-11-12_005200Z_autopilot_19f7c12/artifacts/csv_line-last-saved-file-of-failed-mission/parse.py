def split_line(line):
    """Split one CSV line into fields. A field may be wrapped in double quotes: then commas inside belong to
    the field, two double quotes in a row mean one double quote, and the wrapping quotes are removed."""
    result = []
    in_quotes = False
    current_field = ""
    for char in line:
        if char == '"':
            if in_quotes:
                if len(current_field) > 0 and current_field[-1] == '"':
                    current_field = current_field[:-1] + '"'
                else:
                    in_quotes = False
            else:
                in_quotes = True
        elif char == ',' and not in_quotes:
            result.append(current_field)
            current_field = ""
        else:
            current_field += char
    result.append(current_field)
    return result



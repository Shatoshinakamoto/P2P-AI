def split_line(line):
    result = []
    in_quote = False
    current_token = ""
    for char in line:
        if char == '\\':
            current_token += char
        elif char == '"':
            in_quote = not in_quote
        elif char == ',' and not in_quote:
            result.append(current_token)
            current_token = ""
        else:
            current_token += char
    result.append(current_token)
    return result


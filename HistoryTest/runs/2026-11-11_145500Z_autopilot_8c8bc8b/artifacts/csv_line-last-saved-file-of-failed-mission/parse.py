def split_line(line):
    result = []
    in_quotes = False
    current_token = ''
    for char in line:
        if char == '"':
            in_quotes = not in_quotes
        elif char == ',' and not in_quotes:
            result.append(current_token.strip())
            current_token = ''
        else:
            current_token += char
    result.append(current_token.strip())
    return result

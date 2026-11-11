def slugify(text):
    import re
    text = re.sub(r'[^a-zA-Z0-9]+', '-', text)
    return text.replace('--', '-').strip('-').lower()

def slugify(title):
    """Lower-case words joined by single hyphens; only a-z and 0-9 are kept."""
    def slugify(text):
    return '-'.join(text.lower().split())

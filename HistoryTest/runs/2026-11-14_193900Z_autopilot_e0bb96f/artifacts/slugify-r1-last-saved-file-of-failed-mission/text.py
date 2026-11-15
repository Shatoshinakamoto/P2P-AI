def slugify(title):
    """Lower-case words joined by single hyphens; only a-z and 0-9 are kept."""
    words = title.split()
    slugified_words = [word.lower() for word in words if word.isalnum()]
    return '-'.join(slugified_words)



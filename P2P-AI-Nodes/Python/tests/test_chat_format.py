"""The optional "format" schema of run_inference (p2pnode.ollama.chat_format): only a bounded JSON object is forwarded."""
from p2pnode.ollama import MAX_FORMAT_BYTES, MAX_FORMAT_DEPTH, chat_format


def test_small_schema_is_forwarded():
    schema = {"type": "object", "properties": {"name": {"type": "string", "enum": ["read_file"]}}}
    assert chat_format(schema) is schema


def test_everything_else_is_dropped():
    deep = cur = {}
    for _ in range(MAX_FORMAT_DEPTH + 2):
        cur["properties"] = {}
        cur = cur["properties"]
    for bad in (None, "json", [{"type": "object"}], {}, deep, {"description": "a" * MAX_FORMAT_BYTES}, {"x": {1, 2}}):
        assert chat_format(bad) is None, bad

import unittest
from config import merge


class T(unittest.TestCase):
    def test_flat(self):
        self.assertEqual(merge({'a': 1, 'b': 2}, {'b': 3}), {'a': 1, 'b': 3})
    def test_nested_keeps_siblings(self):
        got = merge({'db': {'host': 'x', 'port': 1}}, {'db': {'port': 2}})
        self.assertEqual(got, {'db': {'host': 'x', 'port': 2}})
    def test_inputs_unchanged(self):
        base = {'db': {'port': 1}, 'n': 1}
        over = {'db': {'port': 2}}
        merge(base, over)
        self.assertEqual(base, {'db': {'port': 1}, 'n': 1})
        self.assertEqual(over, {'db': {'port': 2}})
    def test_result_is_separate(self):
        base = {'db': {'port': 1}}
        got = merge(base, {})
        got['db']['port'] = 5
        self.assertEqual(base['db']['port'], 1)
    def test_value_replaces_dict(self):
        self.assertEqual(merge({'db': {'port': 1}}, {'db': None}), {'db': None})

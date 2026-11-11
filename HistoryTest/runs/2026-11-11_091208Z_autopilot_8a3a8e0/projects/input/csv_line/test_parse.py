import unittest
from parse import split_line


class T(unittest.TestCase):
    def test_plain(self):
        self.assertEqual(split_line('a,b,c'), ['a', 'b', 'c'])
    def test_empty_fields(self):
        self.assertEqual(split_line('a,,c,'), ['a', '', 'c', ''])
    def test_quoted_comma(self):
        self.assertEqual(split_line('1,"Smith, Ann",x'), ['1', 'Smith, Ann', 'x'])
    def test_escaped_quote(self):
        self.assertEqual(split_line('"say ""hi""",2'), ['say "hi"', '2'])

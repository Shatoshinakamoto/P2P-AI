import unittest
from store import Store
from report import report


class T(unittest.TestCase):
    def setUp(self):
        self.s = Store()
        self.s.add('pear', 2)
        self.s.add('apple', 3)
    def test_sorted(self):
        self.assertEqual(report(self.s), 'apple: 3\npear: 2')
    def test_sold_out_is_gone(self):
        self.s.remove('pear', 2)
        self.assertEqual(report(self.s), 'apple: 3')
    def test_partial(self):
        self.s.remove('apple', 1)
        self.assertEqual(self.s.items['apple'], 2)
    def test_too_many(self):
        with self.assertRaises(ValueError):
            self.s.remove('apple', 9)

import unittest
from cache import LRU


class T(unittest.TestCase):
    def test_get_put(self):
        c = LRU(2)
        c.put('a', 1)
        self.assertEqual(c.get('a'), 1)
        self.assertIsNone(c.get('b'))
    def test_evicts_oldest(self):
        c = LRU(2)
        c.put('a', 1)
        c.put('b', 2)
        c.put('c', 3)
        self.assertIsNone(c.get('a'))
        self.assertEqual(c.get('c'), 3)
    def test_get_refreshes(self):
        c = LRU(2)
        c.put('a', 1)
        c.put('b', 2)
        c.get('a')
        c.put('c', 3)
        self.assertEqual(c.get('a'), 1)
        self.assertIsNone(c.get('b'))
    def test_update_keeps_size(self):
        c = LRU(2)
        c.put('a', 1)
        c.put('b', 2)
        c.put('a', 9)
        c.put('c', 3)
        self.assertEqual(c.get('a'), 9)
        self.assertIsNone(c.get('b'))

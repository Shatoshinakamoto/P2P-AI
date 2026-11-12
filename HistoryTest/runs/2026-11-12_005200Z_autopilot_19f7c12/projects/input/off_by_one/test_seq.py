import unittest
from seq import last_n


class T(unittest.TestCase):
    def test_two(self):
        self.assertEqual(last_n([1, 2, 3, 4], 2), [3, 4])
    def test_all(self):
        self.assertEqual(last_n([1, 2], 2), [1, 2])
    def test_zero(self):
        self.assertEqual(last_n([1, 2, 3], 0), [])

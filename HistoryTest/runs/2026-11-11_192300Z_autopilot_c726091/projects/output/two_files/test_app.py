import unittest
from app import volume


class T(unittest.TestCase):
    def test_middle(self):
        self.assertEqual(volume(5), 5)
    def test_low(self):
        self.assertEqual(volume(-3), 0)
    def test_high(self):
        self.assertEqual(volume(42), 10)

import unittest
from ranges import merge


class T(unittest.TestCase):
    def test_empty(self):
        self.assertEqual(merge([]), [])
    def test_overlap(self):
        self.assertEqual(merge([[1, 4], [3, 6]]), [[1, 6]])
    def test_touching(self):
        self.assertEqual(merge([[1, 2], [2, 3]]), [[1, 3]])
    def test_unsorted(self):
        self.assertEqual(merge([[8, 9], [1, 3], [2, 5]]), [[1, 5], [8, 9]])
    def test_inside(self):
        self.assertEqual(merge([[1, 10], [2, 3]]), [[1, 10]])

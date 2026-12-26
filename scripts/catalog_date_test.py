"""python3 -m unittest scripts/catalog_date_test.py"""
import importlib.util
import os
import unittest

s = importlib.util.spec_from_file_location("catalog_date", os.path.join(os.path.dirname(os.path.abspath(__file__)), "catalog-date.py"))
m = importlib.util.module_from_spec(s)
s.loader.exec_module(m)
OLD, OUT, NOW = "2026-12-20T00:00:00+00:00", "2026-12-23T17:47:18+00:00", "2026-12-26T16:30:00+00:00"


def cat(date, params):
    return {"generated_at": date, "modules": [{"id": "vivace", "params": params}]}


class Date(unittest.TestCase):
    def test_new_content_under_the_date_that_is_out(self):
        self.assertEqual(m.dated(cat(OUT, "b"), cat(OUT, "a"), NOW), NOW)

    def test_nothing_new(self):
        self.assertIsNone(m.dated(cat(OUT, "a"), cat(OUT, "a"), NOW))

    def test_a_later_date_of_its_own(self):
        self.assertIsNone(m.dated(cat(NOW, "b"), cat(OUT, "a"), NOW))

    def test_an_older_one_is_refused(self):
        with self.assertRaises(SystemExit):
            m.dated(cat(OLD, "b"), cat(OUT, "a"), NOW)


if __name__ == "__main__":
    unittest.main()

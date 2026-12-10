"""Exercise the Markdown image opener through the builtin file-upload parser."""

import base64
import unittest

from docreader.parser.markdown_parser import MarkdownImageUtil
from docreader.parser.parser import Parser


PNG = (
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4"
    "z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"
)
IMAGE = f"![example](data:image/png;base64,{PNG})"


class MarkdownImageOpenerTests(unittest.TestCase):
    def parse(self, text):
        return Parser().parse_file("sample.md", "md", text.encode())

    def assert_preserved(self, text):
        doc = self.parse(text)
        self.assertEqual(doc.content, text)
        self.assertEqual(doc.images, {})

    def assert_one(self, before="", after="", alt="example"):
        real = f"![{alt}](data:image/png;base64,{PNG})"
        doc = self.parse(before + real + after)
        self.assertEqual(len(doc.images), 1)
        path, payload = next(iter(doc.images.items()))
        self.assertTrue(path.startswith("images/") and path.endswith(".png"))
        self.assertEqual(payload, PNG)
        self.assertEqual(doc.content, before + f"![{alt}]({path})" + after)

    def test_linked_and_reference_before_inline_code(self):
        for previous in ("![linked](logo.png)", "![reference][logo]"):
            with self.subTest(previous=previous):
                self.assert_preserved(f"{previous} and `{IMAGE}`")

    def test_escaped_linked_and_reference_before_real_image(self):
        for previous in ("![linked](logo.png)", "![reference][logo]"):
            with self.subTest(previous=previous):
                self.assert_one(before=f"\\{previous} and ")

    def test_mixed_code_escaped_real_and_linked(self):
        self.assert_one(before=f"`` {IMAGE} ` `` and \\{IMAGE} then ", after=" ![outside](a.png)")

    def test_normal_and_literal_closing_bracket(self):
        for alt in ("example", r"C:\photos\image]v2", r"escaped\](square)"):
            with self.subTest(alt=alt):
                self.assert_one(alt=alt)

    def test_backslash_parity_and_unmatched_backticks(self):
        self.assert_preserved(f"\\{IMAGE}")
        self.assert_one(before="\\\\")
        self.assert_one(before="`unclosed ")

    def test_code_block_boundaries(self):
        self.assert_preserved(f"`example on two lines\n{IMAGE}`")
        self.assert_one(before="`not closed\n\n", after=" `")
        self.assert_one(before=f"```md\n{IMAGE}\n```\n")

    def test_nonreplacing_helper_collects_only_real_bytes(self):
        raw = f"![linked](a.png) `{IMAGE}` \\{IMAGE} {IMAGE}"
        text, images = MarkdownImageUtil().extract_base64(raw, replace=False)
        self.assertEqual(text, raw)
        self.assertEqual(list(images.values()), [base64.b64decode(PNG)])

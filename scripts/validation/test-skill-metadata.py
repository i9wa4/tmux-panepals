"""Check discovery and boundary labels independently in both Skill inventories."""

from pathlib import Path
import subprocess
import tempfile
import unittest


VALIDATOR = Path(__file__).with_name("validate-skill-metadata.sh")


class SkillMetadataTests(unittest.TestCase):
    def test_description_labels_in_canonical_and_generated_entries(self):
        cases = [
            ("description: USE FOR: example tasks.", False, True),
            ("description: DO NOT USE FOR: other tasks.", True, False),
            ("description: generic entry.", True, True),
            ("description: USE FOR: example tasks. DO NOT USE FOR: other tasks.", False, False),
            ("description: DO NOT USE FOR: other tasks. USE FOR: example tasks.", False, False),
            ("description: |\n  USE FOR: example tasks.\n  DO NOT USE FOR: other tasks.", False, False),
        ]
        with tempfile.TemporaryDirectory() as temporary:
            for inventory in ("skills", "dist/skills"):
                root = Path(temporary) / inventory
                entry = root / "example" / "SKILL.md"
                entry.parent.mkdir(parents=True)
                for description, missing_discovery, missing_boundary in cases:
                    with self.subTest(inventory=inventory, description=description):
                        entry.write_text(
                            f"---\nname: example\nlicense: MIT\n{description}\n---\n\n"
                            "Detailed procedure.\n"
                        )
                        result = subprocess.run(
                            ["bash", str(VALIDATOR), str(root)],
                            capture_output=True, text=True, check=False,
                        )
                        self.assertEqual("description must include USE FOR:" in result.stderr,
                                         missing_discovery, result.stderr)
                        self.assertEqual("description must include DO NOT USE FOR:" in result.stderr,
                                         missing_boundary, result.stderr)
                        self.assertEqual(result.returncode == 0,
                                         not (missing_discovery or missing_boundary), result.stderr)


if __name__ == "__main__":
    unittest.main()

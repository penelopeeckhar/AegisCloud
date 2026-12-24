import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
import remediate  # noqa: E402


def finding(package, installed, fixed, cve="CVE-1", kind="python-pkg"):
    return {"id": cve, "type": kind, "package": package, "installed": installed, "fixed": fixed, "severity": "HIGH"}


class Remediate(unittest.TestCase):
    def test_findings_ignore_unfixable_and_duplicates(self):
        vuln = {"VulnerabilityID": "CVE-1", "PkgName": "a", "InstalledVersion": "1", "Severity": "HIGH"}
        fixable = {**vuln, "FixedVersion": "2"}
        data = {"Results": [{"Type": "pip", "Vulnerabilities": [vuln, fixable, fixable]}, {"Type": "npm"}]}
        self.assertEqual(len(remediate.findings(data)), 1)
        self.assertEqual(remediate.findings({"Results": None}), [])

    def test_smallest_version_that_fixes_everything(self):
        items = [finding("Flask", "3.1.1", "2.3.9, 3.1.3"), finding("flask", "3.1.1", "3.1.10", "CVE-2")]
        self.assertEqual(remediate.target_versions(items), {"flask": "3.1.10"})

    def test_requirements(self):
        text = "Flask==3.1.1\nmysql-connector-python==9.4.0  # driver\n"
        new = remediate.update_requirements(
            text, {"flask": "3.1.3", "mysql-connector-python": "9.5.0", "werkzeug": "3.1.6", "pip": "26.0"})
        self.assertEqual(new, "Flask==3.1.3\nmysql-connector-python==9.5.0  # driver\n"
                              "werkzeug==3.1.6  # transitive, security fix\n")

    def test_never_downgrades(self):
        self.assertEqual(remediate.update_requirements("a==2.0\n", {"a": "1.9"}), "a==2.0\n")

    def test_pin_base_images(self):
        text = "FROM python:3.12-slim AS builder\nRUN x\nFROM --platform=linux/amd64 node:22@sha256:old\nFROM builder AS final\n"
        self.assertEqual(
            remediate.pin_base_images(text, lambda image: "sha256:" + image.split(":")[0]),
            "FROM python:3.12-slim@sha256:python AS builder\nRUN x\n"
            "FROM --platform=linux/amd64 node:22@sha256:node\nFROM builder AS final\n")

    def test_report(self):
        before = [finding("a", "1", "2"), finding("b", "1", "2", "CVE-2")]
        text = remediate.report("auth", before, before[:1])
        self.assertIn("**2 before, 1 after**", text)
        self.assertIn("| to review | HIGH | CVE-1 |", text)
        self.assertIn("| fixed | HIGH | CVE-2 |", text)


if __name__ == "__main__":
    unittest.main()

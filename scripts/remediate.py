#!/usr/bin/env python3
"""Turn a Trivy report into source changes (used by .github/workflows/remediate.yml).

  remediate.py count  REPORT                    number of fixable findings
  remediate.py fix    SERVICE_DIR REPORT        update dependencies and base images
  remediate.py report NAME BEFORE AFTER         Markdown summary for the pull request

Python and npm dependencies and base images are updated. Java dependencies are
only listed: their versions come from the Spring Boot parent and need a review.
"""
import json
import pathlib
import re
import subprocess
import sys

# Shipped by the base image, not by requirements.txt.
BASE_IMAGE_PYTHON = {"pip", "setuptools", "wheel"}


def version_key(version):
    return tuple(int(n) for n in re.findall(r"\d+", version))


def normalise(name):
    return re.sub(r"[-_.]+", "-", name).lower()


def findings(report):
    """Fixable findings of a Trivy JSON report, without duplicates."""
    found = {}
    for result in report.get("Results") or []:
        for v in result.get("Vulnerabilities") or []:
            if v.get("FixedVersion"):
                item = {
                    "id": v["VulnerabilityID"], "type": result.get("Type", ""),
                    "package": v["PkgName"], "installed": v["InstalledVersion"],
                    "fixed": v["FixedVersion"], "severity": v["Severity"],
                }
                found[(item["id"], item["package"], item["installed"])] = item
    return list(found.values())


def target_versions(items):
    """Smallest version of each package that fixes all its findings."""
    targets = {}
    for item in items:
        candidates = [f.strip() for f in item["fixed"].split(",")]
        newer = [c for c in candidates if version_key(c) > version_key(item["installed"])]
        if not newer:
            continue
        name = normalise(item["package"])
        best = min(newer, key=version_key)
        if name not in targets or version_key(best) > version_key(targets[name]):
            targets[name] = best
    return targets


def update_requirements(text, targets):
    """Raise the pins; a vulnerable transitive dependency gets its own pin."""
    remaining = {k: v for k, v in targets.items() if k not in BASE_IMAGE_PYTHON}
    lines = []
    for line in text.splitlines():
        match = re.match(r"\s*([A-Za-z0-9._-]+)(\[[^\]]*\])?==([^\s;#]+)(.*)$", line)
        if match and normalise(match[1]) in remaining:
            wanted = remaining.pop(normalise(match[1]))
            if version_key(wanted) > version_key(match[3]):
                line = f"{match[1]}{match[2] or ''}=={wanted}{match[4]}"
        lines.append(line)
    lines += [f"{name}=={version}  # transitive, security fix" for name, version in sorted(remaining.items())]
    return "\n".join(lines) + "\n"


def resolve_digest(image):
    return subprocess.run(
        ["docker", "buildx", "imagetools", "inspect", image, "--format", "{{.Manifest.Digest}}"],
        check=True, capture_output=True, text=True,
    ).stdout.strip()


def pin_base_images(dockerfile, resolve=resolve_digest):
    """Pin every external FROM to the current digest of its tag."""
    stages, digests, lines = set(), {}, []
    for line in dockerfile.splitlines():
        match = re.match(r"(FROM\s+(?:--\S+\s+)*)([^\s@]+)(?:@sha256:\w+)?(\s+AS\s+(\S+))?\s*$", line, re.I)
        if match:
            image = match[2]
            if image not in stages and image != "scratch" and "$" not in image:
                if image not in digests:
                    digests[image] = resolve(image)
                line = f"{match[1]}{image}@{digests[image]}{match[3] or ''}"
            if match[4]:
                stages.add(match[4])
        lines.append(line)
    return "\n".join(lines) + "\n"


def fix(service, items):
    service = pathlib.Path(service)
    python = [i for i in items if i["type"] in ("python-pkg", "pip")]
    requirements = service / "requirements.txt"
    if python and requirements.exists():
        requirements.write_text(update_requirements(requirements.read_text(), target_versions(python)))
    if any(i["type"] in ("node-pkg", "npm") for i in items) and (service / "package-lock.json").exists():
        # Stays within the version ranges of package.json. Exit code 1 only
        # means that some findings are left, the second scan reports them.
        subprocess.run(["npm", "audit", "fix", "--package-lock-only"], cwd=service, check=False)
    dockerfile = service / "Dockerfile"
    dockerfile.write_text(pin_base_images(dockerfile.read_text()))


def report(name, before, after):
    left = {(i["id"], i["package"]) for i in after}
    out = [f"### {name}", "", f"Fixable HIGH/CRITICAL findings: **{len(before)} before, {len(after)} after**.", "",
           "| Result | Severity | CVE | Package | Installed | Fixed in |", "| --- | --- | --- | --- | --- | --- |"]
    for i in sorted(before, key=lambda i: (i["severity"], i["package"], i["id"])):
        result = "to review" if (i["id"], i["package"]) in left else "fixed"
        out.append(f"| {result} | {i['severity']} | {i['id']} | {i['package']} | {i['installed']} | {i['fixed']} |")
    return "\n".join(out) + "\n"


def load(path):
    return findings(json.loads(pathlib.Path(path).read_text()))


def main(args):
    match args:
        case ["count", path]:
            print(len(load(path)))
        case ["fix", service, path]:
            fix(service, load(path))
        case ["report", name, before, after]:
            print(report(name, load(before), load(after)))
        case _:
            sys.exit(__doc__)


if __name__ == "__main__":
    main(sys.argv[1:])

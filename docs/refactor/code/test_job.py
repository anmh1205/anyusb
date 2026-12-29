"""Run with python3 docs/refactor/code/test_job.py in a disposable local Git repo created by this test."""
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


class Scheduler(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name) / "edit"
        self.root.mkdir()
        shutil.copytree(Path(__file__).resolve().parents[1], self.root / "docs/refactor")
        self.git("init", "-q", "-b", "feature/refactor-device")
        self.git("config", "user.name", "Local test")
        self.git("config", "user.email", "test@example.invalid")
        self.git("config", "commit.gpgsign", "false")
        self.git("add", "docs/refactor")
        self.git("commit", "-qm", "Load isolated test plan")

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.root, text=True).strip()

    def job(self, *args, reject=False):
        result = subprocess.run([sys.executable, "docs/refactor/job.py", *args],
                                cwd=self.root, capture_output=True, text=True)
        if reject:
            self.assertNotEqual(result.returncode, 0, args)
            self.assertIn("BLOCKED", result.stderr)
        else:
            self.assertEqual(result.returncode, 0, str(args)+result.stderr)
        return result.stdout

    def report(self, k):
        content = self.job("report", k).splitlines()
        content[2] = "STATUS: "+("PASS" if k.startswith("G") else "READY")
        for i in range(3, 7):
            content[i] = content[i].split(":")[0]+": synthetic scheduler fixture"
        f = self.root.parent / "reports" / (k+".md")
        f.write_text("\n".join(content)+"\n", encoding="utf-8")
        return f

    def test_rejections_and_recovery(self):
        self.job("start", "W01", reject=True)
        self.git("switch", "-q", "-c", "other")
        self.job("start", "W00", reject=True)
        self.git("switch", "-q", "feature/refactor-device")
        self.job("start", "W00")
        self.job("start", "W00", reject=True)
        self.job("check", "W00", reject=True)
        self.report("U100")
        bad = self.root / "unowned.txt"
        bad.write_text("unowned")
        self.job("commit", "U100", "Refuse unrelated path", reject=True)
        bad.unlink()
        f = self.root / "tools/refactor/baseline/fixture with spaces.txt"
        f.parent.mkdir(parents=True)
        f.write_text("snapshot\n")
        self.job("check", "W00")
        self.job("commit", "G100", "Too early", reject=True)
        gate = self.report("G100")
        self.job("commit", "U100", "Save synthetic baseline")
        self.job("done", "W00", reject=True)
        gate.unlink()
        self.report("G100")
        self.job("done", "W00")
        self.assertIn("W01 NEXT", self.job("wave"))
        self.job("start", "W01")
        self.job("report", "U100", reject=True)

    def test_overlap_and_dependency(self):
        path = self.root / "docs/refactor/jobs/dot-1.md"
        old = path.read_text(encoding="utf-8")
        path.write_text(old.replace("SUA: agent/platform/device.go", "SUA: agent/platform/windows/**"), encoding="utf-8")
        self.job("validate", reject=True)
        path.write_text(old.replace("SAU: G100", "SAU: G699", 1), encoding="utf-8")
        self.job("validate", reject=True)

    def test_every_assignment(self):
        waves = self.job("list").strip().splitlines()
        seen = set()
        for line in waves:
            w, _, *group = line.split()
            self.job("start", w)
            for k in group:
                brief = self.job("brief", k)
                self.assertIn("## "+k+" · ", brief)
                self.assertNotIn(k, seen)
                seen.add(k)
                if k.startswith("G"):
                    continue
                scope = next(x for x in brief.splitlines() if x.startswith("SUA: ")).split()[1]
                f = self.root / scope.replace("/**", "/synthetic.txt")
                f.parent.mkdir(exist_ok=True, parents=True)
                f.write_text(k+"\n", encoding="utf-8")
                self.report(k)
            self.job("check", w)
            for k in group[:-1]:
                self.job("commit", k, "Test ownership for "+k)
            self.report(group[-1])
            self.job("done", w)
        self.assertEqual(self.job("wave").strip(), "COMPLETE")
        self.assertEqual(len(seen), 26)


if __name__ == "__main__":
    unittest.main(verbosity=2)

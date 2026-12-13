"""Exercise verifier admission with synthetic tools; never run a product test.

Uses Python's standard library and an existing pwsh/sh. No tool installation or
network access. Fake Go commands write an invocation log inside TemporaryDirectory.
"""

import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


BUILD = Path(__file__).resolve().parent


class NativeAdmission(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="smartdns-verify-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.log = self.root / "calls.txt"
        self.bin = self.root / "bin"
        self.bin.mkdir()
        (self.bin / "go.ps1").write_text(
            "Add-Content -LiteralPath $env:SMARTDNS_TEST_LOG -Value ($args -join ' ')\n"
            "if ($args[0] -eq 'env') {\n"
            "  $values = $env:SMARTDNS_TEST_GO_ENV | ConvertFrom-Json\n"
            "  if ($args -contains '-json') { $env:SMARTDNS_TEST_GO_ENV; exit 0 }\n"
            "  foreach ($key in $args[1..($args.Length-1)]) { $values.$key }\n"
            "}\nexit 0\n",
            encoding="utf-8",
        )
        shell_go = self.bin / "go"
        shell_go.write_text(
            '#!/bin/sh\nprintf "%s\\n" "$*" >> "$SMARTDNS_TEST_LOG"\n'
            'if [ "$1" = env ]; then\n  shift\n  for key do\n'
            '    case "$key" in\n'
            '      CGO_ENABLED) echo "$SMARTDNS_TEST_CGO" ;;\n'
            '      GOOS) echo "$SMARTDNS_TEST_OS" ;;\n'
            '      GOARCH) echo "$SMARTDNS_TEST_ARCH" ;;\n'
            '      GOHOSTOS) echo "$SMARTDNS_TEST_HOST_OS" ;;\n'
            '      GOHOSTARCH) echo "$SMARTDNS_TEST_HOST_ARCH" ;;\n'
            '    esac\n  done\nfi\nexit 0\n',
            encoding="utf-8",
        )
        shell_go.chmod(0o700)

    def check_case(self, runner, cgo, target, host):
        values = {
            "CGO_ENABLED": cgo,
            "GOOS": target[0],
            "GOARCH": target[1],
            "GOHOSTOS": host[0],
            "GOHOSTARCH": host[1],
        }
        env = dict(
            os.environ,
            PATH=str(self.bin) + os.pathsep + os.environ.get("PATH", ""),
            SMARTDNS_TEST_LOG=str(self.log),
            SMARTDNS_TEST_GO_ENV=json.dumps(values),
            SMARTDNS_TEST_CGO=cgo,
            SMARTDNS_TEST_OS=target[0],
            SMARTDNS_TEST_ARCH=target[1],
            SMARTDNS_TEST_HOST_OS=host[0],
            SMARTDNS_TEST_HOST_ARCH=host[1],
        )
        if self.log.exists():
            self.log.unlink()
        if runner == "pwsh":
            command = [shutil.which("pwsh"), "-NoProfile", "-File", str(BUILD / "verify.ps1"), "-RequireNative"]
        else:
            command = [shutil.which("sh"), str(BUILD / "verify.sh"), "--require-native"]
        result = subprocess.run(command, env=env, capture_output=True, text=True, timeout=15)
        calls = self.log.read_text(encoding="utf-8-sig").splitlines() if self.log.exists() else []
        return result, calls

    def verify_runner(self, runner):
        scenarios = [
            ("non_cgo", "0", ("linux", "amd64"), ("linux", "amd64")),
            ("cross_os", "1", ("linux", "amd64"), ("windows", "amd64")),
            ("cross_arch", "1", ("linux", "arm64"), ("linux", "amd64")),
            ("unsupported_windows", "1", ("windows", "amd64"), ("windows", "amd64")),
            ("unsupported_linux_arch", "1", ("linux", "386"), ("linux", "386")),
        ]
        for label, cgo, target, host in scenarios:
            with self.subTest(runner=runner, scenario=label):
                result, calls = self.check_case(runner, cgo, target, host)
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertIn("BLOCKED", result.stdout + result.stderr)
                self.assertFalse(any(c.startswith(("test ", "vet ", "build ")) for c in calls), calls)
        for arch in ("amd64", "arm64"):
            with self.subTest(runner=runner, native=arch):
                result, calls = self.check_case(runner, "1", ("linux", arch), ("linux", arch))
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertEqual(sum(c.startswith("test ") for c in calls), 1, calls)
                self.assertEqual(sum(c.startswith("vet ") for c in calls), 1, calls)
                self.assertEqual(sum(c.startswith("build ") for c in calls), 1, calls)

    @unittest.skipUnless(shutil.which("pwsh"), "existing pwsh unavailable")
    def test_powershell_native_admission(self):
        self.verify_runner("pwsh")

    @unittest.skipUnless(shutil.which("sh"), "existing sh unavailable")
    def test_shell_native_admission(self):
        self.verify_runner("sh")


if __name__ == "__main__":
    unittest.main(verbosity=2)

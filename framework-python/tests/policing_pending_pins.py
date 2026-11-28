# SPDX-License-Identifier: Apache-2.0

"""The pending pins that read this repository's CI leg, Makefile, contrib LICENSE, the
client's harness and stub sources, and the client's contract directory.

They run under the port's `policing` command, `python3 -m unittest discover -p
'policing_*.py'`, and not under its `test` command, whose discovery reads test*.py
only. The harness seam detector is test_pending_pins.py's; the contrib LICENSE
detector is the contrib directory gaining a LICENSE-shaped file.
"""

import os
import re
import unittest

from knowledge_collector import DESCRIBE_TOOL_NAME, describe_contract_json

from . import support
from .test_pending_pins import (
    _CLIENT_CONTRACT,
    _EXTERNALCOLLECTOR,
    _KNOWN_CONTRACT_FILES,
    _STUB_PROVIDER,
    _harness_package_source,
    _read,
    _seam_variables,
    _stdio_def_env,
    _stub_modes,
    _third_contract_files,
)

_CONTRIB_DIR = os.path.join("cmd", "collectors", "contrib")
_PORT_LICENSE = os.path.join(support.PORT_ROOT, "LICENSE")

# A LICENSE-shaped file, in the spellings this repository could plausibly use.
_LICENSE_SHAPED = re.compile(r"^(LICEN[SC]E|COPYING|NOTICE)")


class HarnessSeamPinTest(unittest.TestCase):
    def test_the_harness_still_builds_its_provider_from_the_test_binary(self):
        """THE CONTROL FOR THE SEAM PIN'S SKIP (the last row of this class), and it is what makes the skip a report
        rather than a shrug: the reason there is no seam is that the construction
        point is still the unseamed one, observed here rather than assumed."""
        source = _read(self, _STUB_PROVIDER)
        if source is None:
            self.skipTest("the client's stub-provider source is out of reach from this copy of the port")
        if _seam_variables(source):
            self.skipTest("the seam has landed; this control describes the pre-seam tree and no longer applies")
        self.assertIn("os.Executable()", _stdio_def_env(source))

    def test_the_skip_protocol_names_the_mode_the_external_collector_does_not_emulate(self):
        """ROW 15, keyed on the SEAM rather than on one sentence of prose. This
        port's stub declares NO mode unemulated, so its own leg never takes this
        path -- and a row that is only ever green proves nothing, which is why the
        protocol is asserted against the harness."""
        source = _read(self, _STUB_PROVIDER)
        if source is None:
            self.skipTest("the client's stub-provider source is out of reach from this copy of the port")
        if not _seam_variables(source):
            self.skipTest(
                "PENDING PIN (the port-infrastructure ticket): the seam has not landed, so there is no external "
                "collector for a mode to be unemulated BY. This port's stub emulates all %d modes and declares none "
                "unemulated." % len(_stub_modes())
            )
        # The skip lives wherever the seam does, which is the harness package rather
        # than the stub provider's own file.
        package = _harness_package_source(source)
        skips = re.findall(r"t\.Skipf?\(([^\n]*)", package)
        self.assertNotEqual(
            skips, [], "the seam has landed and %s carries no t.Skip at all, so an unemulated mode is silent" % _EXTERNALCOLLECTOR
        )
        self.assertTrue(
            any("mode" in skip for skip in skips),
            "the seam has landed and no skip in %s names the mode; the skips found are %s" % (_EXTERNALCOLLECTOR, skips),
        )

    def test_this_ports_stub_declares_no_mode_unemulated(self):
        """The half of row 15 that IS decidable today."""
        import conformance_stub as stub

        self.assertEqual(len(stub.MODES), len(set(stub.MODES)), "a mode is named twice: %s" % (stub.MODES,))
        if support.client_stub_source() is None:
            self.skipTest("the client's stub source is out of reach; the mode set has no authority to match")
        self.assertEqual(sorted(stub.MODES), sorted(_stub_modes()))

    def test_the_seam_variable_the_ci_leg_must_set_is_the_one_the_harness_reads(self):
        source = _read(self, _STUB_PROVIDER)
        if source is None:
            self.skipTest("the client's stub-provider source is out of reach from this copy of the port")
        variables = _seam_variables(source)
        if not variables:
            self.skipTest(
                "PENDING PIN (the port-infrastructure ticket): stdioDefEnv in %s reads no environment variable, so "
                "there is no seam to point at this port's conformance stub. The detector is the CONSTRUCT -- any "
                "os.Getenv in that function -- so a seam under any variable name activates this row." % _STUB_PROVIDER
            )
        root = support.require_repo_root(self)
        # The leg sets the variables through the make target it drives, so the
        # setter is the workflow OR the Makefile; a name in neither is unset.
        setters = support.read_text(os.path.join(root, ".github", "workflows", "ci.yml")) + support.read_text(
            os.path.join(root, "Makefile")
        )
        for variable in variables:
            with self.subTest(variable):
                self.assertIn(
                    variable,
                    setters,
                    "the harness reads %s and neither a CI leg nor the make target it drives sets it; a seam "
                    "variable that is unset falls back to the Go stub, and a fallback run is identical in every "
                    "count" % variable,
                )


class LicensePinTest(unittest.TestCase):
    def test_the_port_carries_an_apache_2_license(self):
        """The half that is decidable today, so the pin below is about DRIFT
        rather than about presence."""
        text = support.read_text(_PORT_LICENSE)
        self.assertIn("Apache License", text)
        self.assertIn("Version 2.0, January 2004", text)
        self.assertIn("http://www.apache.org/licenses/LICENSE-2.0", text)

    def test_it_is_a_byte_copy_of_the_contrib_root_license(self):
        """THE DETECTOR IS A LICENSE-SHAPED FILE APPEARING IN THE CONTRIB
        DIRECTORY, under any name, rather than one path this port guessed."""
        root = support.require_repo_root(self)
        directory = os.path.join(root, _CONTRIB_DIR)
        if not os.path.isdir(directory):
            self.skipTest("PENDING PIN (the framework-README ticket): %s does not exist" % _CONTRIB_DIR)
        # BOTH SPELLINGS AND THE TWO NEIGHBOURING CONVENTIONS. Measured: a
        # detector keyed on LICENSE alone stayed SKIPPED when a planted
        # LICENCE.txt landed, which is the exact failure mode this rewrite
        # exists to remove -- one letter is enough to silence a pin forever.
        candidates = sorted(n for n in os.listdir(directory) if _LICENSE_SHAPED.match(n.upper()))
        if not candidates:
            self.skipTest(
                "PENDING PIN (the framework-README ticket): %s carries no LICENSE-shaped file, so this port's LICENSE "
                "has nothing authoritative to be a byte copy OF. It ships the unmodified Apache-2.0 text meanwhile; "
                "the files there today are %s." % (_CONTRIB_DIR, sorted(os.listdir(directory)))
            )
        self.assertEqual(
            candidates, ["LICENSE"], "the contrib directory carries %s and this port pins against LICENSE" % candidates
        )
        self.assertEqual(
            support.read_bytes(os.path.join(directory, candidates[0])),
            support.read_bytes(_PORT_LICENSE),
            "this port's LICENSE has drifted from the contrib root LICENSE",
        )

    def test_every_shipped_python_file_carries_the_spdx_marker(self):
        missing = []
        for dirpath, dirnames, filenames in os.walk(support.PORT_ROOT):
            dirnames[:] = [d for d in dirnames if d != "__pycache__"]
            for name in sorted(filenames):
                if not name.endswith(".py"):
                    continue
                path = os.path.join(dirpath, name)
                if "SPDX-License-Identifier: Apache-2.0" not in support.read_text(path).split("\n\n")[0]:
                    missing.append(os.path.relpath(path, support.PORT_ROOT))
        self.assertEqual(missing, [])

    def test_the_control_the_spdx_walk_found_files(self):
        count = 0
        for dirpath, dirnames, filenames in os.walk(support.PORT_ROOT):
            dirnames[:] = [d for d in dirnames if d != "__pycache__"]
            count += sum(1 for name in filenames if name.endswith(".py"))
        self.assertGreater(count, 15, "the walk found almost no Python; the row above would pass over nothing")


class DescribeToolPinTest(unittest.TestCase):
    """The row keys on the describe work's OWN seam: a third file joining the
    client's contract directory."""

    def test_the_describe_schema_this_port_ships_is_the_clients_third_contract_file(self):
        support.require_repo_root(self)
        third = _third_contract_files(self)
        if not third:
            self.skipTest(
                "PENDING PIN (the describe-tool ticket): the client's contract directory carries only %s, so the "
                "describe schema has not landed. This port ships its own copy and validates its declaration against "
                "it meanwhile; the detector is a THIRD file appearing there under any name."
                % (list(_KNOWN_CONTRACT_FILES),)
            )
        self.assertEqual(
            third,
            ["collector_describe.schema.json"],
            "the client's contract directory gained %s and this port ships collector_describe.schema.json" % third,
        )
        root = support.require_repo_root(self)
        authoritative = support.read_bytes(os.path.join(root, _CLIENT_CONTRACT, third[0]))
        self.assertEqual(
            authoritative.decode("utf-8"),
            describe_contract_json().decode("utf-8"),
            "this port's copy of the describe schema has drifted from the client's file",
        )

    def test_the_fixed_describe_tool_name_agrees_with_the_clients_constant(self):
        root = support.require_repo_root(self)
        if not _third_contract_files(self):
            self.skipTest(
                "PENDING PIN (the describe-tool ticket): the describe schema has not joined the client's contract "
                "directory, so the client declares no describe tool yet. This port serves it under %r; the client "
                "must know a tool's name before it can call any tool, so the two constants have to agree."
                % DESCRIBE_TOOL_NAME
            )
        found = {}
        for dirpath, dirnames, filenames in os.walk(os.path.join(root, "cmd", "knowledge")):
            dirnames[:] = [d for d in dirnames if d != "testdata"]
            for name in filenames:
                if not name.endswith(".go") or name.endswith("_test.go"):
                    continue
                source = support.read_text(os.path.join(dirpath, name))
                for match in re.finditer(r'(\w*[Dd]escribe\w*)\s*=\s*"([^"]+)"', source):
                    found[match.group(1)] = match.group(2)
        self.assertNotEqual(
            found,
            {},
            "the describe schema has landed and no Go constant under cmd/knowledge names a describe tool, so nothing "
            "on the client side declares the name this port serves (%r)" % DESCRIBE_TOOL_NAME,
        )
        self.assertIn(
            DESCRIBE_TOOL_NAME,
            found.values(),
            "this port serves the describe tool as %r and the client's describe constants are %s"
            % (DESCRIBE_TOOL_NAME, found),
        )


if __name__ == "__main__":
    unittest.main()

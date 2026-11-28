# SPDX-License-Identifier: Apache-2.0

"""THE PENDING PINS — tests that exist to turn red when sibling work lands.

Several facts this port depends on belong to tickets that had not landed when it
was written. Each is carried here as a test that OBSERVES THE LANDED ARTIFACT and
FAILS BY NAME when it disagrees, skipping only while the artifact is absent.

EVERY DETECTOR KEYS ON THE SIBLING'S LANDING, NEVER ON A NAME THIS PORT GUESSED,
and that distinction is the whole design. A guard written as "does the client's
source contain <the string I expect>" does not pass vacuously -- it never runs at
all, and a skip nobody reads is indistinguishable from a pin that will never fire.
Measured: an earlier draft of every pin below stayed SKIPPED when its awaited
artifact was planted under a plausible alternative spelling. The detectors are
therefore STRUCTURAL:

  * the harness seam        -> any os.Getenv inside the harness's stdio builder
  * the skip protocol       -> the same seam existing, then a skip naming a mode
  * the describe tool       -> the client's contract directory gaining a THIRD
                               schema file, which is the describe work's own seam

A DETECTOR THAT FIRES AND A SHAPE THAT DISAGREES IS A FAILURE, not a skip, and
every message quotes what was actually found.

The rows that read the client's harness and stub sources and its contract
directory run from policing_pending_pins.py, under the port's policing command,
and import these detectors; the collector-add row stays here.
"""

import os
import re
import subprocess
import sys
import tempfile
import unittest

from . import support

_EXTERNALCOLLECTOR = os.path.join("cmd", "knowledge", "internal", "externalcollector")
_STUB_PROVIDER = os.path.join(_EXTERNALCOLLECTOR, "stubprovider_test.go")
_CLIENT_CONTRACT = os.path.join(_EXTERNALCOLLECTOR, "contract")

# The two files the client's contract directory carried before the describe work.
# A THIRD file appearing there is that work's own seam and is what activates the
# two describe pins.
_KNOWN_CONTRACT_FILES = ("collector_input.schema.json", "collector_output.schema.json")

_SAMPLE = os.path.join(support.PORT_ROOT, "sample_collector.py")

# THE SAMPLE'S SERVED TOOL NAME, read off its own ToolSpec rather than typed
# here, because the declaration no longer carries one: the frozen contract has no
# tool key, so the listing is the only authority for the name and this reads the
# same source the listing renders from.
def _sample_tool_name():
    sys.path.insert(0, support.PORT_ROOT)
    import sample_collector

    return sample_collector.DirectoryCollector().tool().name

def _read(test, relative):
    root = support.require_repo_root(test)
    path = os.path.join(root, relative)
    return support.read_text(path) if os.path.isfile(path) else None


def _third_contract_files(test):
    """Every file in the client's contract directory beyond the two known ones.

    EMPTY means the describe work has not landed. This is a structural detector:
    it names no file the port hoped for, so a third schema under any spelling
    activates the pins.
    """
    root = support.repo_root()
    if root is None:
        return []
    directory = os.path.join(root, _CLIENT_CONTRACT)
    if not os.path.isdir(directory):
        return []
    return sorted(n for n in os.listdir(directory) if n not in _KNOWN_CONTRACT_FILES and not n.startswith("."))


def _harness_package_source(source):
    """Every test file of the client's harness package, the stub provider first.

    The stdio registration builder's construction chain spans several files once
    the seam exists (the builder delegates to a registration helper in one file
    which reads the seam variable through a command resolver in another), so a
    detector scoped to one file reports the pre-seam tree forever.
    """
    root = support.repo_root()
    if root is None:
        return source
    package = os.path.join(root, _EXTERNALCOLLECTOR)
    parts = [source]
    for name in sorted(os.listdir(package)):
        if name.endswith("_test.go") and name != os.path.basename(_STUB_PROVIDER):
            parts.append(support.read_text(os.path.join(package, name)))
    return "\n".join(parts)


def _go_func_bodies(source):
    """Top-level Go function bodies by name, methods keyed by their bare name."""
    bodies = {}
    for chunk in re.split(r"\n(?=func )", "\n" + source):
        match = re.match(r"func (?:\([^)]*\)\s*)?(\w+)", chunk)
        if match:
            bodies.setdefault(match.group(1), chunk)
    return bodies


def _stdio_def_env(source):
    """The harness's stdio-registration builder and every function it reaches.

    The construct under observation is the CHAIN that builds a stdio registration,
    not one function's text: the bodies are unioned by following calls from
    stdioDefEnv through the package, so a helper extracted from it stays inside
    the observed construct.
    """
    bodies = _go_func_bodies(_harness_package_source(source))
    if "stdioDefEnv" not in bodies:
        raise AssertionError("the harness package carries no stdioDefEnv; the construction point was renamed")
    seen, queue = [], ["stdioDefEnv"]
    while queue:
        name = queue.pop()
        if name in seen:
            continue
        seen.append(name)
        for callee in re.findall(r"\b(\w+)\(", bodies[name]):
            if callee in bodies and callee not in seen:
                queue.append(callee)
    return "\n".join(bodies[name] for name in seen)


def _seam_variables(source):
    """The environment variables the harness's stdio builder reads, resolved.

    EMPTY means the seam has not landed. It keys on the CONSTRUCT -- any
    os.Getenv or os.LookupEnv reachable from the builder -- rather than on a
    variable name, so a seam under any spelling activates the pins that wait on it.
    """
    package = _harness_package_source(source)
    block = _stdio_def_env(source)
    return [
        _resolve_go_const(package, token)
        for token in re.findall(r"os\.(?:Getenv|LookupEnv)\((\w+|\"[^\"]+\")\)", block)
    ]


def _resolve_go_const(source, token):
    if token.startswith('"'):
        return token.strip('"')
    match = re.search(r'^\s*%s\s*=\s*"([^"]+)"' % re.escape(token), source, re.MULTILINE)
    return match.group(1) if match else token


def _stub_modes():
    source = support.read_text(support.client_stub_source())
    start = source.index("// Stub modes.")
    end = source.index("\n)\n", start)
    return re.findall(r'^\s*stubMode\w+\s*=\s*"([^"]+)"', source[start:end], re.MULTILINE)


class CollectorAddFillPinTest(unittest.TestCase):
    """Row 11c — `knowledge collector add` fills the entry from the describe
    result, which is the ONLY exercise of the client's fill path in this ticket.

    ITS ASSERTION IS NOT ITS GUARD. An earlier draft skipped on "the word describe
    is absent from the client's collector-add source" and then asserted the same
    predicate, so planting a comment that merely mentioned the word turned it
    green while nothing filled anything. The guard is now the describe work's own
    seam; the assertion is the SHAPE OF THE WRITTEN ENTRY against the declaration
    the sample serves.
    """

    def _declared(self):
        sys.path.insert(0, support.PORT_ROOT)
        import sample_collector

        return sample_collector.DirectoryCollector().describe().render()

    def test_the_written_entry_carries_the_fields_the_declaration_declares(self):
        support.require_repo_root(self)
        if not _third_contract_files(self):
            self.skipTest(
                "PENDING PIN (the describe-tool ticket): the describe schema has not joined the client's contract "
                "directory, so `collector add` has no describe result to fill an entry from. When it lands, this row "
                "registers this port's sample collector and reads the declared fields back out of the written entry."
            )
        binary = os.environ.get("KNOWLEDGE_BIN", "")
        if not binary or not os.path.isfile(binary):
            self.skipTest(
                "the describe fill has landed but KNOWLEDGE_BIN names no client binary (%r); this row registers "
                "through the real client, so it needs one" % binary
            )

        declared = self._declared()
        with tempfile.TemporaryDirectory() as scratch:
            completed = subprocess.run(
                [binary, "collector", "add", "--tool", _sample_tool_name(), "sample-py", "--", sys.executable, _SAMPLE],
                cwd=scratch,
                capture_output=True,
                timeout=120,
                env={"HOME": scratch, "PATH": os.environ.get("PATH", "/usr/bin:/bin"), "TMPDIR": tempfile.gettempdir()},
            )
            self.assertEqual(
                completed.returncode,
                0,
                (completed.stdout + completed.stderr).decode("utf-8", "replace"),
            )
            entry = _entry(scratch, "sample-py")

        rendered = json_dumps(entry)
        # THE TOOL NAME COMES FROM THE LISTING, not from the declaration: the
        # frozen contract carries no tool key, so the name asserted here is the
        # one the sample's own ToolSpec serves.
        self.assertEqual(entry.get("tool"), _sample_tool_name(), "the collect tool name did not reach the entry")
        for node_type in declared["node_types"]:
            self.assertIn(node_type, rendered, "the node vocabulary did not reach the entry: %s" % rendered)
        for edge_type in declared["edge_types"]:
            self.assertIn(edge_type, rendered, "the edge vocabulary did not reach the entry: %s" % rendered)
        for env_name in declared.get("environment", []):
            self.assertIn(env_name["name"], rendered, "the declared environment name did not reach the entry")
            self.assertIn(env_name["class"], rendered, "the declared environment class did not reach the entry")
        for field in declared.get("behavior", {}).get("bm25_fields", []):
            self.assertIn(field, rendered, "the declared bm25 field list did not reach the entry")

    def test_the_declaration_this_row_compares_against_is_populated(self):
        """A ZERO NEEDS A CONTROL: the row above asserts every declared part
        reached the entry, and it would pass over a declaration that declared
        nothing."""
        declared = self._declared()
        self.assertNotIn("tool", declared, "the frozen contract carries no tool key")
        self.assertGreater(len(declared["node_types"]), 1)
        self.assertGreater(len(declared["edge_types"]), 0)
        self.assertGreater(len(declared["environment"]), 0)
        self.assertIn("behavior", declared)


def json_dumps(value):
    import json

    return json.dumps(value, sort_keys=True)


def _entry(scratch, name):
    """The written entry, read back out of the scratch HOME's collector config."""
    import json

    for relative in (
        os.path.join(".knowledge", "collectors.json"),
        os.path.join(".config", "knowledge", "collectors.json"),
    ):
        path = os.path.join(scratch, relative)
        if os.path.isfile(path):
            document = json.loads(support.read_text(path))
            entries = document.get("collectors", document)
            if name in entries:
                return entries[name]
    raise AssertionError("no collector entry named %r was written under %s" % (name, scratch))


if __name__ == "__main__":
    unittest.main()

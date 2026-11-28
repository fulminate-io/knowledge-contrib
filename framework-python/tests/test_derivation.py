# SPDX-License-Identifier: Apache-2.0

"""The PARITY LIST, DERIVED rather than enumerated, run as a test.

The count this port replicates is not a target and it is not a literal in a
comment: the authority is the knowledge client's contract test files, and the
derivation is a count of their test functions. This file runs it, so a test added
or removed on the client side turns a named row red here instead of leaving a
prose count in a docstring quietly wrong.

IT SKIPS BY NAME OUTSIDE THIS REPOSITORY, because a published copy of this port
carries none of the client's tree.
"""

import os
import re
import unittest

from . import support

_FUNC = re.compile(r"^func (Test\w+)\(", re.MULTILINE)

# The split, stated so a change to it is a change to this file rather than a
# silent drift. Each replicated property, by the number of its class in
# test_contract_gates.py, and the client test that carries it. One client test
# is a table carrying several properties.
_COMPARATOR = "TestCheckToolSchemas_AdmitsTheContractFloorAndRefusesEachShortfall"
_INPUT_CONTRACT = "TestInputContract_RequiresTheCollectIDAndDeclaresContextAsOptional"
REPLICATED = (
    (1, "TestOutputContract_RequiresTheCompletenessAssertionAndDeclaresTheCrossGraphKeys"),
    (2, _INPUT_CONTRACT),
    (3, "TestContractSchemaAndEnvelopeAgree"),
    (4, _COMPARATOR),
    (5, _COMPARATOR),
    (6, _COMPARATOR),
    (7, "TestValidateResultPayload_RefusesNonConformingResults"),
    # Its "result carrying a field the envelope does not define" row.
    (8, "TestRunMCP_ProviderRuntimeFailures"),
    # Its "no structured content" row.
    (9, "TestDecodeResult_RefusesEachNonConformingResult"),
    (10, _INPUT_CONTRACT),
    (11, _COMPARATOR),
    (12, _COMPARATOR),
    (13, _COMPARATOR),
)

# Covered by the env-report rows of the dialing tests, not mirrored: it is a
# PARENT-SIDE spawn rule and a collector is the child.
COVERED_UNIT = "TestChildEnv_EmptyBlockIsAnEmptyEnvironmentNotInheritance"

# The dialing test whose env-report rows carry the covered property.
ENV_REPORT_ARM = "TestRunMCP_StdioChildEnvironmentComesFromTheBlockAlone"

# Excluded by name, with the reason: both are shapes of the CLIENT's own internals
# that a collector library does not hold.
EXCLUDED_UNITS = ("TestContractSummary_StatesTheContextBlock", "TestRunMCP_RecordShapeGuards")

CONTRACT_FILES = ("contract_test.go", "contract_optional_test.go")
HOST_FILES = ("mcphost_test.go", "mcphost_failures_test.go")
# The decoder's refusal table lives beside the incomplete-walk reason it mostly
# covers; it carries property 9.
DECODER_FILES = ("walk_incomplete_reason_test.go",)


class ParityDerivationTest(unittest.TestCase):
    def _functions(self, filenames):
        root = support.require_repo_root(self)
        package = os.path.join(root, "cmd", "knowledge", "internal", "externalcollector")
        found = {}
        for name in filenames:
            path = os.path.join(package, name)
            if not os.path.isfile(path):
                self.fail("the client's %s is missing; the parity list has no authority to derive from" % name)
            found[name] = _FUNC.findall(support.read_text(path))
        return found

    def test_the_four_client_test_files_carry_fourteen_test_functions(self):
        found = self._functions(CONTRACT_FILES + HOST_FILES)
        total = sum(len(v) for v in found.values())
        self.assertEqual(
            total,
            14,
            "the derivation moved: %s. Re-run it and re-split the units before changing this port's suite."
            % {k: len(v) for k, v in found.items()},
        )

    def _units(self, found):
        """The Go-ONLY units: every function of the two contract files, plus the
        two in the host file that dial nothing. The split is by what the function
        DRIVES -- a dialing test spawns or serves a provider -- so the two host-file
        units are named rather than pattern-matched."""
        host_units = (COVERED_UNIT, "TestRunMCP_RecordShapeGuards")
        units = list(found["contract_test.go"]) + list(found["contract_optional_test.go"])
        units += [n for n in found["mcphost_test.go"] if n in host_units]
        return units

    def test_the_eight_units_split_five_replicated_one_covered_two_excluded(self):
        found = self._functions(CONTRACT_FILES + HOST_FILES)
        units = self._units(found)
        self.assertEqual(len(units), 8, "the eight Go-only units: %s" % units)

        replicated_units = sorted({name for _, name in REPLICATED} & set(units))
        self.assertEqual(len(replicated_units), 5, "the units carrying replicated properties: %s" % replicated_units)
        self.assertIn(COVERED_UNIT, units)
        for name in EXCLUDED_UNITS:
            self.assertIn(name, units)
        self.assertCountEqual(units, replicated_units + [COVERED_UNIT] + list(EXCLUDED_UNITS))

    def test_every_replicated_property_names_a_client_test_that_exists(self):
        found = self._functions(CONTRACT_FILES + HOST_FILES + DECODER_FILES)
        names = {n for v in found.values() for n in v}
        self.assertEqual([number for number, _ in REPLICATED], list(range(1, 14)))
        for number, name in REPLICATED:
            self.assertIn(name, names, "property %d's client test is no longer on the client side" % number)

    def test_the_six_dialing_tests_are_the_rest(self):
        found = self._functions(CONTRACT_FILES + HOST_FILES)
        units = set(self._units(found))
        dialing = [n for n in found["mcphost_test.go"] if n not in units] + list(found["mcphost_failures_test.go"])
        self.assertEqual(len(dialing), 6, "the six provider-dialing tests: %s" % dialing)
        self.assertEqual(len(dialing) + len(units), 14, "the six and the eight are the whole derivation")

    def test_this_ports_suite_carries_a_class_for_every_replicated_unit(self):
        """The replication is checked against THIS suite's own class names, so a
        property dropped here is a red rather than a quieter suite."""
        from . import test_contract_gates

        classes = [name for name in dir(test_contract_gates) if name.startswith("Property")]
        self.assertEqual(len(classes), 13, "one class per replicated property: %s" % sorted(classes))
        numbers = sorted(int(name[len("Property"):][:2]) for name in classes)
        self.assertEqual(numbers, list(range(1, 14)))

    def test_the_env_report_arm_that_carries_the_covered_property_is_still_there(self):
        """Property 15's coverage is the env-report rows of one dialing test. If it
        is renamed or removed, the coverage claim in this port's docstrings is stale
        and this row says so."""
        found = self._functions(("mcphost_test.go",))
        self.assertIn(ENV_REPORT_ARM, found["mcphost_test.go"])


if __name__ == "__main__":
    unittest.main()

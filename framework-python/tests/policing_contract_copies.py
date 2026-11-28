# SPDX-License-Identifier: Apache-2.0

"""Row 4 — the two contract files in this port are byte-identical to the
knowledge client's.

A COPY NOTHING COMPARES IS A COPY THAT DRIFTS. The client's package is
unimportable from a published sibling repository in every language, so a copy is
the only shape that ships; this is what keeps it honest. It reads the CLIENT's
file from disk and compares bytes, never a transcription.

These rows run under the port's `policing` command, `python3 -m unittest
discover -p 'policing_*.py'`, and not under its `test` command, whose discovery
reads test*.py only.
"""

import os
import unittest

from knowledge_collector import describe_contract_json, input_contract_json, output_contract_json

from . import support


class ContractCopiesTest(unittest.TestCase):
    def test_the_two_contract_copies_match_the_clients_files(self):
        client = support.require_client_contract(self)
        for filename, embedded in (
            ("collector_input.schema.json", input_contract_json()),
            ("collector_output.schema.json", output_contract_json()),
        ):
            with self.subTest(filename):
                authoritative = support.read_bytes(os.path.join(client, filename))
                self.assertEqual(
                    authoritative.decode("utf-8"),
                    embedded.decode("utf-8"),
                    "this port's copy of %s has drifted from the client's file" % filename,
                )

    def test_the_copies_are_the_files_this_package_actually_reads(self):
        """THE SAME-RUN CONTROL for the comparison above: the bytes the package
        serves come off the disk under knowledge_collector/contract, so a pin that
        compared two reads of the client's own file would prove nothing."""
        for filename, embedded in (
            ("collector_input.schema.json", input_contract_json()),
            ("collector_output.schema.json", output_contract_json()),
            ("collector_describe.schema.json", describe_contract_json()),
        ):
            with self.subTest(filename):
                on_disk = support.read_bytes(os.path.join(support.CONTRACT_DIR, filename))
                self.assertEqual(on_disk, embedded)


if __name__ == "__main__":
    unittest.main()

// package.test.ts — the rows about the PACKAGE rather than about the code it
// contains: the describe tool the package serves.
//
// EVERY ROW THAT READS OUTSIDE THIS PACKAGE SAYS WHICH LAYOUT IT IS IN. This
// suite is the manifest's declared test command, so it runs in the published tree
// as well as here; a row whose subject exists only in this repository SKIPS BY
// NAME with the reason printed rather than passing silently in both.

import assert from "node:assert/strict";
import { test } from "node:test";

import { Ajv2020 } from "ajv/dist/2020.js";

import { SampleCollector } from "../examples/sample-collector.js";
import { DESCRIBE_TOOL_NAME } from "../src/describe.js";
import { describeContractJSON } from "../src/schema.js";
import { newSpeakerDefinition } from "../src/serve.js";

// --- R1.13: the describe tool ---------------------------------------------

test("R1.13 the required describe tool is served, against the landed schema", async () => {
  // THE PIN TURNED. It was an assert.fail keyed on a third schema appearing in
  // the client's contract directory, written before the describe tool's shape was
  // settled and saying so; the shape landed, so this is now the assertion it
  // named: a listing carries the tool and its result validates.
  const definition = newSpeakerDefinition(new SampleCollector());
  const served = definition.tools.map((tool) => tool.name);
  assert.ok(
    served.includes(DESCRIBE_TOOL_NAME),
    `the listing carries ${served.join(", ")} and the describe tool is REQUIRED: a provider without it is refused ` +
      `by \`knowledge collector add\` by name and nothing is written`,
  );

  // ITS ADVERTISED OUTPUT SCHEMA IS THE CONTRACT FILE VERBATIM, which is the
  // property the client's registration gate compares.
  const advertised = definition.tools.find((tool) => tool.name === DESCRIBE_TOOL_NAME);
  assert.ok(advertised !== undefined);
  assert.deepEqual(advertised.outputSchema, JSON.parse(describeContractJSON()));

  const result = await definition.call(DESCRIBE_TOOL_NAME, {});
  assert.notEqual(result.isError, true, JSON.stringify(result));
  const document = result.structuredContent;
  assert.ok(document !== undefined, "the describe tool returned no structured content");

  const ajv = new Ajv2020({ allErrors: true, strict: false });
  const validate = ajv.compile(JSON.parse(describeContractJSON()) as object);
  assert.ok(validate(document), JSON.stringify(validate.errors));

  // AND IT SAYS SOMETHING. A declaration that validates while declaring an empty
  // vocabulary is a collector whose every node is refused at ingest, so the
  // schema alone is not the assertion.
  const declared = document as Record<string, unknown>;
  assert.ok((declared["node_types"] as string[]).length > 0, "the sample declares an empty node vocabulary");
  assert.equal(typeof (declared["behavior"] as Record<string, unknown>)["syncable"], "boolean");
});

import { daybreakTestMessage, daybreakValue, extraBodyForFormat, withDaybreak } from "./daybreak.ts";
import assert from "node:assert/strict";
import test from "node:test";

const blue = '{"access_programs":{"cyber":"daybreak_blue"}}';
test("OAuth profile editing and testing preserve the selected program", () => {
  assert.equal(extraBodyForFormat("codex-plan", blue), blue);
  assert.equal(daybreakValue(blue), "daybreak_blue");
});
test("changing the program preserves unrelated Responses options", () => {
  const result = JSON.parse(
    withDaybreak('{"service_tier":"flex","access_programs":{"biology":"example"}}', "daybreak_blue"),
  );
  assert.deepEqual(result, { service_tier: "flex", access_programs: { biology: "example", cyber: "daybreak_blue" } });
  assert.deepEqual(JSON.parse(withDaybreak(JSON.stringify(result), "")), {
    service_tier: "flex",
    access_programs: { biology: "example" },
  });
  assert.deepEqual(JSON.parse(withDaybreak(blue, "")), {});
});
test("invalid JSON and unsupported program values cannot replace settings", () => {
  for (const raw of ["{", "[]", "null", '{"access_programs":null}'])
    assert.throws(() => withDaybreak(raw, "daybreak_blue"));
  assert.throws(() => withDaybreak("{}", "invented"));
  assert.equal(extraBodyForFormat("anthropic", blue), "{}");
});
test("OK with standard access never claims Daybreak success", () => {
  const result = daybreakTestMessage({
    requested: "daybreak_blue",
    applied: "standard",
    confirmed: false,
    response_complete: true,
  });
  assert.equal(result.warning, true);
  assert.match(result.text, /미적용/);
  assert.match(result.text, /standard/);
});
test("only a completed response confirming Blue reports applied", () => {
  assert.match(
    daybreakTestMessage({
      requested: "daybreak_blue",
      applied: "daybreak_blue",
      confirmed: true,
      response_complete: true,
    }).text,
    /Blue 적용 확인/,
  );
  assert.match(
    daybreakTestMessage({
      requested: "daybreak_blue",
      applied: "daybreak_blue",
      confirmed: false,
      response_complete: false,
    }).text,
    /미확인/,
  );
  assert.match(daybreakTestMessage().text, /미확인/);
});

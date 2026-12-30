import { createBrowserInputQueue } from "./browser-input-queue.ts";
import assert from "node:assert/strict";
import test from "node:test";

test("keyboard and pointer batches cannot overtake an unfinished batch", async () => {
  let release;
  const pending = new Promise((resolve) => {
    release = resolve;
  });
  const delivered = [];
  const send = createBrowserInputQueue(async (events) => {
    if (events[0].text === "a") await pending;
    delivered.push(events[0].text);
  });
  const first = send([{ kind: "text", text: "a" }]);
  const second = send([{ kind: "text", text: "b" }]);
  await Promise.resolve();
  assert.deepEqual(delivered, [], "the later key overtook the first HTTP request");
  release();
  await Promise.all([first, second]);
  assert.deepEqual(delivered, ["a", "b"]);
});

test("a rejected input request is reported without blocking later batches or retrying it", async () => {
  const delivered = [];
  const send = createBrowserInputQueue(async (events) => {
    const text = events[0].text;
    delivered.push(text);
    if (text === "first") throw new Error("connection lost");
  });
  const first = send([{ kind: "text", text: "first" }]);
  const second = send([{ kind: "text", text: "second" }]);
  await assert.rejects(first, /connection lost/);
  await second;
  assert.deepEqual(delivered, ["first", "second"]);
});

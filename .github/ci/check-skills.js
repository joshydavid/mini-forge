import assert from "node:assert/strict";
import { readdir } from "node:fs/promises";

const root = ".agents/skills";
for (const folder of await readdir(root, { withFileTypes: true })) {
  if (!folder.isDirectory()) continue;
  const path = `${root}/${folder.name}/SKILL.md`;
  const text = await Bun.file(path).text();
  const header = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/.exec(text);
  assert(header, `${path} needs YAML frontmatter`);
  const metadata = Bun.YAML.parse(header[1]);
  assert.equal(metadata?.name, folder.name, `${path} must match its folder name`);
  assert(
    typeof metadata.description === "string" && metadata.description.trim(),
    `${path} needs a description`,
  );
}

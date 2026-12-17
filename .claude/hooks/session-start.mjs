import { existsSync, statSync, readFileSync } from "node:fs";
import { join } from "node:path";

const root = process.env.CLAUDE_PROJECT_DIR || process.cwd();
const out = [];

const brief = join(root, ".claude", "handover.md");
if (existsSync(brief)) {
  const when = new Date(statSync(brief).mtimeMs).toLocaleString("en-GB", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" });
  out.push(`A handover brief from ${when} is at .claude/handover.md. If the user is continuing earlier work, read it first.`);
}

const board = join(root, "dev-board", "BOARD.md");
if (existsSync(board)) {
  const section = readFileSync(board, "utf8").split(/^## /m).find((s) => s.startsWith("Open")) ?? "";
  const open = section.split("\n").filter((l) => l.startsWith("- ")).length;
  if (open) out.push(`dev-board/BOARD.md lists ${open} open item${open === 1 ? "" : "s"}.`);
}

if (out.length) console.log(out.join("\n"));

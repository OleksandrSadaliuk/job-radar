import { readFileSync, existsSync, statSync, openSync, readSync, closeSync } from "node:fs";
import { join } from "node:path";

const input = JSON.parse(readFileSync(0, "utf8"));
const transcript = input.transcript_path;
if (input.stop_hook_active || !transcript || !existsSync(transcript)) process.exit(0);

const limitMin = Number(process.env.CLAUDE_BRIEF_AFTER_MIN || 20);
const brief = join(process.env.CLAUDE_PROJECT_DIR || input.cwd || ".", ".claude", "handover.md");
const since = existsSync(brief) ? statSync(brief).mtimeMs : 0;

const tailLines = (path, bytes) => {
  const size = statSync(path).size;
  const start = Math.max(0, size - bytes);
  const buf = Buffer.alloc(size - start);
  const fd = openSync(path, "r");
  readSync(fd, buf, 0, buf.length, start);
  closeSync(fd);
  const text = buf.toString("utf8");
  return (start > 0 ? text.slice(text.indexOf("\n") + 1) : text).split("\n");
};

let workedMs = 0;
let lastEnd = 0;
let lastPrompt = 0;
for (const line of tailLines(transcript, 8 * 1024 * 1024)) {
  let entry;
  try {
    entry = JSON.parse(line);
  } catch {
    continue;
  }
  if (entry.isSidechain) continue;
  if (entry.type === "system" && entry.subtype === "turn_duration") {
    const end = Date.parse(entry.timestamp);
    lastEnd = end;
    if (end > since) workedMs += Math.min(entry.durationMs || 0, end - since);
  } else if (entry.type === "user" && typeof entry.message?.content === "string" && !entry.isMeta) {
    lastPrompt = Date.parse(entry.timestamp);
  }
}
if (lastPrompt > lastEnd) workedMs += Date.now() - Math.max(lastPrompt, since);

const worked = Math.round(workedMs / 60000);
if (worked < limitMin) process.exit(0);

console.log(JSON.stringify({
  decision: "block",
  reason: `About ${worked} min of work since the last brief. Use the handover skill now to update .claude/handover.md, then end your turn with one line saying the brief is updated.`,
}));

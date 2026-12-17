import { readFileSync, existsSync, statSync, writeFileSync, unlinkSync, openSync, readSync, closeSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const input = JSON.parse(readFileSync(0, "utf8"));
const prompt = (input.prompt ?? "").trim();
const transcript = input.transcript_path;
if (prompt.startsWith("/") || !transcript || !existsSync(transcript)) process.exit(0);

const idleLimit = Number(process.env.CLAUDE_GUARD_IDLE_MIN || 60);
const sizeLimit = Number(process.env.CLAUDE_GUARD_MIN_TOKENS || 80000);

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

let last = null;
let compactedSince = false;
for (const line of tailLines(transcript, 8 * 1024 * 1024)) {
  let entry;
  try {
    entry = JSON.parse(line);
  } catch {
    continue;
  }
  if (entry.type === "assistant" && entry.message?.usage && !entry.isSidechain) {
    last = entry;
    compactedSince = false;
  } else if (entry.type === "system" && entry.subtype === "compact_boundary") {
    compactedSince = true;
  }
}
if (!last || compactedSince) process.exit(0);

const u = last.message.usage;
const tokens = (u.input_tokens || 0) + (u.cache_creation_input_tokens || 0) + (u.cache_read_input_tokens || 0);
const idle = (Date.now() - Date.parse(last.timestamp)) / 60000;
if (idle < idleLimit || tokens < sizeLimit) process.exit(0);

const marker = join(tmpdir(), `claude-guard-${input.session_id}.txt`);
if (existsSync(marker) && Date.now() - statSync(marker).mtimeMs < 15 * 60000) {
  unlinkSync(marker);
  process.exit(0);
}
writeFileSync(marker, prompt);

const age = (ms) => {
  const min = Math.round((Date.now() - ms) / 60000);
  return min < 90 ? `${min} min` : `${Math.round(min / 60)} h`;
};
const brief = join(process.env.CLAUDE_PROJECT_DIR || input.cwd || ".", ".claude", "handover.md");
const first = existsSync(brief)
  ? `1. Cheapest: start a new session and say "continue from .claude/handover.md" (brief written ${age(statSync(brief).mtimeMs)} ago).`
  : `1. Run /handover here (one full-price read), then start a new session and say "continue from .claude/handover.md".`;

process.stderr.write([
  `Session guard: ${Math.round(idle)} min idle, about ${Math.round(tokens / 1000)}k tokens in context.`,
  `The prompt cache has most likely expired, so this message would re-read all of it at full price.`,
  first,
  `2. /compact <focus>: also one full-price read, then this session continues smaller.`,
  `3. Send the message again within 15 min to continue here anyway.`,
  `Your message was not sent. A copy is in ${marker}`,
].join("\n") + "\n");
process.exit(2);

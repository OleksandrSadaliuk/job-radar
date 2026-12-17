import { readFileSync, existsSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { dirname, extname, join } from "node:path";

const input = JSON.parse(readFileSync(0, "utf8"));
const file = input.tool_input?.file_path;
if (!file || !existsSync(file)) process.exit(0);

const root = process.env.CLAUDE_PROJECT_DIR || input.cwd || process.cwd();
const ext = extname(file).toLowerCase();
const run = (cmd, args, cwd) => spawnSync(cmd, args, { cwd, stdio: "ignore", timeout: 30000 });
const jsLike = [".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"];

if (ext === ".go") {
  run("gofmt", ["-w", file]);
} else if (ext === ".rs") {
  run("cargo", ["fmt"], dirname(file));
} else if (ext === ".cs") {
  const tools = join(root, ".config", "dotnet-tools.json");
  if (existsSync(tools) && readFileSync(tools, "utf8").includes("csharpier")) {
    run("dotnet", ["csharpier", "format", file], root);
  }
} else if (jsLike.includes(ext)) {
  const prettier = join(root, "node_modules", "prettier", "bin", "prettier.cjs");
  if (existsSync(prettier)) run(process.execPath, [prettier, "--write", file], root);
}

process.exit(0);

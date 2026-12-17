import { readFileSync } from "node:fs";

const input = JSON.parse(readFileSync(0, "utf8"));
const path = (input.tool_input?.file_path ?? "").replaceAll("\\", "/");
const name = path.split("/").pop().toLowerCase();

const reason = /(^|\/)\.git\//.test(path)
  ? "inside .git"
  : /^\.env(\.(?!example$|sample$|template$)[^/]+)?$/.test(name)
    ? "an env file that may hold secrets"
    : name === "secrets.json" || /^appsettings\.(production|secrets?|local|[^/]*\.local)\.json$/.test(name)
      ? "a settings file that may hold secrets"
      : null;

if (reason) {
  process.stderr.write(`Blocked: ${path} is ${reason}. Ask the user to change it by hand.\n`);
  process.exit(2);
}

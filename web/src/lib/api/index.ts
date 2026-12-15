// The ARTEX API client: one module per resource, merged into the single `api`
// object the application uses. Callers import from "@/lib/api".

import { agents } from "./agents";
import { assets } from "./assets";
import { auth } from "./auth";
import { browser } from "./browser";
import { chatbridge } from "./chatbridge";
import { commands } from "./commands";
import { companies } from "./companies";
import { conversations } from "./conversations";
import { exploration } from "./exploration";
import { intercept } from "./intercept";
import { llm } from "./llm";
import { mcp } from "./mcp";
import { notify } from "./notify";
import { settings } from "./settings";
import { skills } from "./skills";
import { stats } from "./stats";
import { sync } from "./sync";
import { system } from "./system";
import { tasks } from "./tasks";
import { tools } from "./tools";
import { traffic } from "./traffic";
import { visibility } from "./visibility";
import { workspace } from "./workspace";

export * from "./client";
export * from "./side-questions";

export const api = {
  ...system,
  ...auth,
  ...tasks,
  ...browser,
  ...stats,
  ...workspace,
  ...assets,
  ...companies,
  ...exploration,
  ...traffic,
  ...settings,
  ...notify,
  ...chatbridge,
  ...llm,
  ...agents,
  ...conversations,
  ...tools,
  ...mcp,
  ...sync,
  ...skills,
  ...visibility,
  ...intercept,
  ...commands,
};

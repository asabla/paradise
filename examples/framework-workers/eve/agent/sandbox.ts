import { defineSandbox } from "eve/sandbox";
import { OpenShell } from "./lib/openshell.mjs";

export const environment = OpenShell.environment();
export default defineSandbox(() => environment.open());

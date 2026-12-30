/**
 * Identity-provider sign-in scripts are a commercial plugin feature.
 * This build never downloads or runs one.
 */
export function hasPluginScript(provider: any) {
  return false;
}

export async function runPluginSignIn(application: any, provider: any, method: string) {
  return;
}

/**
 * This private Community build has no Casdoor Cloud promotion or cloud-console links.
 * The exported names remain so existing console layout code compiles unchanged.
 */
export function showCloudPromo(account: any): boolean {
  return false;
}

export function showCloudLoginLink(): boolean {
  return false;
}

export function getCloudUrl(placement: string, path = "/"): string {
  return "";
}

export function CloudHeaderButton() {
  return null;
}

export function CloudSidebarCard({collapsed}: {collapsed: boolean}) {
  return null;
}

export function CloudDashboardBanner() {
  return null;
}

export function CloudMenuItem() {
  return null;
}

export function getCloudConsoleUrl(): string {
  return "";
}

export function showCloudOwnerLink(application: any): boolean {
  return false;
}

export function CloudOwnerLink() {
  return null;
}

export function CloudLoginLink() {
  return null;
}

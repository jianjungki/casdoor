/**
 * Delegated administration is a commercial feature and is not available in this build.
 * The exports stay for existing console code, but no account is treated as a delegated admin.
 */
export interface DelegatedAdminInfo {
  active: boolean;
  groups: string[];
  rootGroups?: string[];
  applications: string[];
  actions: string[];
  message?: string;
}

export function getDelegatedAdmin(account: any): DelegatedAdminInfo | null {
  return null;
}

export function isDelegatedAdmin(account: any): boolean {
  return false;
}

export function canDelegated(account: any, action: string): boolean {
  return false;
}

export function isDelegatedAdminOf(account: any, user: any): boolean {
  return false;
}

export function isDelegatedRootGroup(account: any, groupName: string): boolean {
  return false;
}

export const PANEL = '__panel__';

export function backupTarget(explicit: string | null, currentSite: string, admin: boolean) {
  const selection = explicit ?? currentSite;
  // Empty domain_id is reserved for an explicit administrator request.
  const requestDomain = selection === PANEL ? (admin ? '' : null) : selection || null;
  return { selection, requestDomain };
}

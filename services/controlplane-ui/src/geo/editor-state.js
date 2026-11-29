export function zoneSaveIntent(selectedZone, feature) {
  if (!selectedZone) return 'create';
  return String(feature?.id) === String(selectedZone.id) ? 'update' : 'replace';
}

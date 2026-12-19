export function getSettingsTab(target, isAdmin) {
  if (target === 'globalNodeProcessing') return 4;
  if (target === 'ai') return 5;
  if (target === 'backup' && isAdmin) return 8;
  if (target === 'databaseMigration' && isAdmin) return 9;
}

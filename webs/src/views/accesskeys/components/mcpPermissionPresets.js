export function keyPermissionPreset(modules, access) {
  return Object.fromEntries(
    modules.filter(({ explicit }) => !explicit).map(({ name, write }) => [name, access === 'write' && write ? 'write' : 'read'])
  );
}
